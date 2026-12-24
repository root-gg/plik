package common

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	uuid "github.com/nu7hatch/gouuid"
	"golang.org/x/crypto/bcrypt"
)

// SessionCookieName Cookie key
const SessionCookieName = "plik-session"

// XSRFCookieName Cookie key
const XSRFCookieName = "plik-xsrf"

// unlockTimeout is how long the cookie of an unlocked upload is valid
const unlockTimeout = 24 * time.Hour

// GenerateAuthenticationSignatureKey create a new random key
func GenerateAuthenticationSignatureKey() (s *Setting) {
	key := GenerateRandomID(64)
	return &Setting{
		Key:   AuthenticationSignatureKeySettingKey,
		Value: key,
	}
}

// SessionAuthenticator to generate and authenticate session cookies
type SessionAuthenticator struct {
	SignatureKey   string
	SecureCookies  bool
	SessionTimeout int
	Path           string
}

// GenAuthCookies generate a sign a jwt session cookie to authenticate a user
func (sa *SessionAuthenticator) GenAuthCookies(user *User) (sessionCookie *http.Cookie, xsrfCookie *http.Cookie, err error) {
	// Generate session jwt
	// Generate xsrfToken first
	xsrfToken, err := uuid.NewV4()
	if err != nil {
		return nil, nil, fmt.Errorf("unable to generate xsrf token")
	}

	// Create JWT claims
	claims := jwt.MapClaims{
		"uid":            user.ID,
		"xsrf":           xsrfToken.String(),
		"created_at":     strconv.FormatInt(time.Now().Unix(), 10),
		"session_digest": user.SessionDigest(),
	}
	session := jwt.NewWithClaims(jwt.SigningMethodHS512, claims)

	sessionString, err := session.SignedString([]byte(sa.SignatureKey))
	if err != nil {
		return nil, nil, fmt.Errorf("unable to sign session cookie : %s", err)
	}

	// Store session jwt in secure cookie
	sessionCookie = &http.Cookie{}
	sessionCookie.HttpOnly = true
	sessionCookie.SameSite = http.SameSiteLaxMode
	sessionCookie.Name = SessionCookieName
	sessionCookie.Value = sessionString
	sessionCookie.MaxAge = sa.SessionTimeout
	sessionCookie.Path = sa.Path

	// Store xsrf token cookie
	xsrfCookie = &http.Cookie{}
	xsrfCookie.HttpOnly = false
	xsrfCookie.SameSite = http.SameSiteLaxMode
	xsrfCookie.Name = XSRFCookieName
	xsrfCookie.Value = xsrfToken.String()
	xsrfCookie.MaxAge = sa.SessionTimeout
	xsrfCookie.Path = sa.Path

	if sa.SecureCookies {
		sessionCookie.Secure = true
		xsrfCookie.Secure = true
	}

	return sessionCookie, xsrfCookie, nil
}

// getSignatureKey return the key to verify a jwt, after checking its signing algorithm
func (sa *SessionAuthenticator) getSignatureKey(t *jwt.Token) (any, error) {
	if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
		return nil, fmt.Errorf("unexpected signing method : %v", t.Header["alg"])
	}

	return []byte(sa.SignatureKey), nil
}

// ParseSessionCookie parse and validate the session cookie
// The caller must check that sessionDigest still matches the user
func (sa *SessionAuthenticator) ParseSessionCookie(value string) (uid string, xsrf string, sessionDigest string, err error) {
	session, err := jwt.Parse(value, sa.getSignatureKey)
	if err != nil {
		return "", "", "", err
	}

	// Get the user id
	userValue, ok := session.Claims.(jwt.MapClaims)["uid"]
	if ok {
		uid, ok = userValue.(string)
		if !ok || uid == "" {
			return "", "", "", fmt.Errorf("invalid user from session cookie")
		}
	} else {
		return "", "", "", fmt.Errorf("missing user from session cookie")
	}

	// Get the xsrf token
	xsrfValue, ok := session.Claims.(jwt.MapClaims)["xsrf"]
	if ok {
		xsrf, ok = xsrfValue.(string)
		if !ok || xsrf == "" {
			return "", "", "", fmt.Errorf("invalid xsrf token from session cookie")
		}
	} else {
		return "", "", "", fmt.Errorf("missing xsrf token from session cookie")
	}

	// Check that the session didn't expire yet.
	// It's better to not trust MaxAge too much as it's based on client time
	// This also allows invalidating too old sessions when rolling out the feature and when the configuration is updated
	createdAtValue, ok := session.Claims.(jwt.MapClaims)["created_at"]
	if ok {
		createdAtStrValue, ok := createdAtValue.(string)
		if !ok || createdAtStrValue == "" {
			return "", "", "", fmt.Errorf("invalid creation date from session cookie")
		}
		createdAt, err := strconv.ParseInt(createdAtStrValue, 10, 64)
		if err != nil {
			return "", "", "", fmt.Errorf("unable to parse creation date from session cookie")
		}
		if time.Now().After(time.Unix(createdAt, 0).Add(time.Duration(sa.SessionTimeout) * time.Second)) {
			return "", "", "", fmt.Errorf("session timeout")
		}
	} else {
		return "", "", "", fmt.Errorf("missing creation date from session cookie")
	}

	// Sessions opened before Plik 1.5 don't have a session digest. Logging in again
	// also saves the permanent ID of GitHub and Google users.
	sessionDigest, ok = session.Claims.(jwt.MapClaims)["session_digest"].(string)
	if !ok {
		return "", "", "", fmt.Errorf("missing session digest from session cookie")
	}

	return uid, xsrf, sessionDigest, nil
}

// unlockCookieName return the name of the cookie of an unlocked upload, e.g. plik-unlock-<upload ID>
func unlockCookieName(upload *Upload) string {
	return "plik-unlock-" + upload.ID
}

// GenUnlockCookie generate the cookie that gives a browser the same access to an upload as its password
func (sa *SessionAuthenticator) GenUnlockCookie(upload *Upload) (cookie *http.Cookie, err error) {
	claims := jwt.MapClaims{
		"upload": upload.ID,
		"exp":    time.Now().Add(unlockTimeout).Unix(),
	}
	value, err := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString([]byte(sa.SignatureKey))
	if err != nil {
		return nil, fmt.Errorf("unable to sign unlock cookie : %s", err)
	}

	return &http.Cookie{
		Name:     unlockCookieName(upload),
		Value:    value,
		Path:     sa.Path,
		MaxAge:   int(unlockTimeout.Seconds()),
		Secure:   sa.SecureCookies,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}, nil
}

// CheckUnlockCookie return true if the request has a valid unlock cookie for this upload
func (sa *SessionAuthenticator) CheckUnlockCookie(req *http.Request, upload *Upload) bool {
	cookie, err := req.Cookie(unlockCookieName(upload))
	if err != nil {
		return false
	}

	token, err := jwt.Parse(cookie.Value, sa.getSignatureKey)
	return err == nil && token.Claims.(jwt.MapClaims)["upload"] == upload.ID
}

// Logout delete session cookies
func Logout(resp http.ResponseWriter, sa *SessionAuthenticator) {
	sessionCookie, xsrfCookie, _ := sa.Logout()
	http.SetCookie(resp, sessionCookie)
	http.SetCookie(resp, xsrfCookie)
}

// Logout generate logout session cookies
func (sa *SessionAuthenticator) Logout() (sessionCookie *http.Cookie, xsrfCookie *http.Cookie, err error) {
	// Delete session cookie
	sessionCookie = &http.Cookie{}
	sessionCookie.HttpOnly = true
	sessionCookie.SameSite = http.SameSiteLaxMode
	sessionCookie.Name = SessionCookieName
	sessionCookie.Value = ""
	sessionCookie.MaxAge = -1
	sessionCookie.Path = sa.Path

	// Store xsrf token cookie
	xsrfCookie = &http.Cookie{}
	xsrfCookie.HttpOnly = false
	xsrfCookie.SameSite = http.SameSiteLaxMode
	xsrfCookie.Name = XSRFCookieName
	xsrfCookie.Value = ""
	xsrfCookie.MaxAge = -1
	xsrfCookie.Path = sa.Path

	if sa.SecureCookies {
		sessionCookie.Secure = true
		xsrfCookie.Secure = true
	}

	return sessionCookie, xsrfCookie, nil
}

// HashPassword return bcrypt password hash ( with salt )
func HashPassword(password string) (string, error) {
	if len(password) > 72 {
		return "", fmt.Errorf("password is too long, maximum 72 bytes")
	}
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 14)
	return string(bytes), err
}

// CheckPasswordHash check password against bcrypt password hash
func CheckPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}
