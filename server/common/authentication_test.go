package common

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

func TestSessionAuthenticator(t *testing.T) {
	setting := GenerateAuthenticationSignatureKey()
	maxAge := 60
	path := "/path"
	sa := &SessionAuthenticator{SignatureKey: setting.Value, SecureCookies: true, SessionTimeout: maxAge, Path: path}

	user := NewUser("local", "user")
	user.Password = "password hash"

	sessionCookie, xsrfCookie, err := sa.GenAuthCookies(user)
	require.NoError(t, err, "unable to generate cookies")
	require.NotNil(t, sessionCookie, "missing session cookie")
	require.NotNil(t, xsrfCookie, "missing xsrf cookie")

	require.NotNil(t, sessionCookie, "missing session cookie")
	require.Equal(t, maxAge, sessionCookie.MaxAge, "invalid session cookie max age")
	require.Equal(t, path, sessionCookie.Path, "invalid session cookie path")
	require.True(t, sessionCookie.Secure, "invalid session cookies not secure")
	require.True(t, sessionCookie.HttpOnly, "session cookie readable by scripts")
	require.Equal(t, http.SameSiteLaxMode, sessionCookie.SameSite, "invalid session cookie SameSite")

	require.NotNil(t, xsrfCookie, "missing xsrf cookie")
	require.Equal(t, maxAge, xsrfCookie.MaxAge, "invalid xsrf cookie max age")
	require.Equal(t, path, xsrfCookie.Path, "invalid xsrf cookie path")
	require.True(t, xsrfCookie.Secure, "invalid xsrf cookie not secure")
	require.Equal(t, http.SameSiteLaxMode, xsrfCookie.SameSite, "invalid xsrf cookie SameSite")

	session, err := sa.ParseSessionCookie(sessionCookie.Value)
	require.NoError(t, err, "unable to parse session cookie")
	require.Equal(t, user.ID, session.UserID, "invalid user id")
	require.Equal(t, xsrfCookie.Value, session.XSRFToken, "invalid xsrf token")
	require.Equal(t, user.SessionDigest(), session.Digest, "invalid session digest")
}

func TestParseSessionCookie(t *testing.T) {
	sa := &SessionAuthenticator{SignatureKey: "key", SessionTimeout: 60}

	// An upgrade must keep the sessions open: same names and types as in Plik 1.5
	claims := func() jwt.MapClaims {
		return jwt.MapClaims{"uid": "local:user", "xsrf": "xsrf", "created_at": strconv.FormatInt(time.Now().Unix(), 10), "session_digest": "digest"}
	}
	parse := func(claims jwt.MapClaims) (*Session, error) {
		value, err := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString([]byte(sa.SignatureKey))
		require.NoError(t, err, "unable to sign session")
		return sa.ParseSessionCookie(value)
	}

	session, err := parse(claims())
	require.NoError(t, err, "unable to parse session cookie")
	require.Equal(t, "local:user", session.UserID, "invalid user id")
	require.Equal(t, "xsrf", session.XSRFToken, "invalid xsrf token")
	require.Equal(t, "digest", session.Digest, "invalid session digest")

	for name, message := range map[string]string{"uid": "incomplete", "xsrf": "incomplete", "session_digest": "incomplete", "created_at": "session timeout"} {
		incomplete := claims()
		delete(incomplete, name)
		_, err = parse(incomplete)
		RequireError(t, err, message)
	}

	expired := claims()
	expired["created_at"] = strconv.FormatInt(time.Now().Add(-61*time.Second).Unix(), 10)
	_, err = parse(expired)
	RequireError(t, err, "session timeout")
}

func TestUnlockCookie(t *testing.T) {
	sa := &SessionAuthenticator{SignatureKey: "key", SecureCookies: true, Path: "/path"}
	upload := &Upload{ID: "upload"}

	cookie, err := sa.GenUnlockCookie(upload)
	require.NoError(t, err, "unable to generate cookie")
	require.Equal(t, "plik-unlock-upload", cookie.Name, "invalid cookie name")
	require.Equal(t, 24*60*60, cookie.MaxAge, "invalid cookie max age")
	require.Equal(t, "/path", cookie.Path, "invalid cookie path")
	require.True(t, cookie.Secure, "cookie is not secure")
	require.True(t, cookie.HttpOnly, "cookie is not http only")
	require.Equal(t, http.SameSiteLaxMode, cookie.SameSite, "invalid cookie SameSite")

	req := httptest.NewRequest("GET", "/", nil)
	require.False(t, sa.CheckUnlockCookie(req, upload), "missing cookie")
	req.AddCookie(cookie)
	require.True(t, sa.CheckUnlockCookie(req, upload), "valid cookie")

	otherKey := &SessionAuthenticator{SignatureKey: "other"}
	require.False(t, otherKey.CheckUnlockCookie(req, upload), "cookie signed with another key")

	// The cookie of an upload renamed to open another one
	other := &Upload{ID: "other"}
	req = httptest.NewRequest("GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: unlockCookieName(other), Value: cookie.Value})
	require.False(t, sa.CheckUnlockCookie(req, other), "cookie of another upload")
}

func TestUnlockCookieExpired(t *testing.T) {
	sa := &SessionAuthenticator{SignatureKey: "key"}
	upload := &Upload{ID: "upload"}

	claims := jwt.MapClaims{"upload": upload.ID, "exp": time.Now().Add(-time.Second).Unix()}
	value, err := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString([]byte(sa.SignatureKey))
	require.NoError(t, err, "unable to sign cookie")

	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: unlockCookieName(upload), Value: value})
	require.False(t, sa.CheckUnlockCookie(req, upload), "expired cookie")
}

func TestLogout(t *testing.T) {
	path := "/path"

	rr := httptest.NewRecorder()
	(&SessionAuthenticator{SecureCookies: true, Path: path}).Logout(rr)
	require.Equal(t, 2, len(rr.Result().Cookies()), "missing response cookies")

	var sessionCookie *http.Cookie
	var xsrfCookie *http.Cookie

	for _, cookie := range rr.Result().Cookies() {
		if cookie.Name == SessionCookieName {
			sessionCookie = cookie
		}
		if cookie.Name == XSRFCookieName {
			xsrfCookie = cookie
		}
	}

	require.NotNil(t, sessionCookie, "missing session cookie")
	require.Equal(t, -1, sessionCookie.MaxAge, "invalid session cookie")
	require.Equal(t, path, sessionCookie.Path, "invalid session cookie path")
	require.True(t, sessionCookie.Secure, "invalid session cookie not secure")
	require.Equal(t, http.SameSiteLaxMode, sessionCookie.SameSite, "invalid session cookie SameSite")

	require.NotNil(t, xsrfCookie, "missing xsrf cookie")
	require.Equal(t, -1, xsrfCookie.MaxAge, "invalid xsrf cookie")
	require.Equal(t, path, xsrfCookie.Path, "invalid xsrf cookie path")
	require.True(t, xsrfCookie.Secure, "invalid xsrf cookie not secure")
	require.Equal(t, http.SameSiteLaxMode, xsrfCookie.SameSite, "invalid xsrf cookie SameSite")
}

func TestHashPassword(t *testing.T) {
	hash, err := HashPassword("password")
	require.NoError(t, err, "hash password error")

	ok := CheckPasswordHash("password", hash)
	require.True(t, ok)

	ok = CheckPasswordHash("invalid", hash)
	require.False(t, ok)
}

func TestHashPasswordTooLong(t *testing.T) {
	// 72 bytes should work
	password72 := strings.Repeat("a", 72)
	_, err := HashPassword(password72)
	require.NoError(t, err, "72 byte password should be accepted")

	// 73 bytes should fail
	password73 := password72 + "a"
	_, err = HashPassword(password73)
	require.Error(t, err, "73 byte password should be rejected")
	require.Contains(t, err.Error(), "too long")
}
