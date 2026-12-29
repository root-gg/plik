package common

import (
	"fmt"
	"net/http"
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

// Session is the signed content of a session cookie
type Session struct {
	UserID    string `json:"uid"`
	XSRFToken string `json:"xsrf"`
	CreatedAt int64  `json:"created_at,string"`
	Digest    string `json:"session_digest"` // user.SessionDigest() when the session was opened
	jwt.RegisteredClaims
}

// NewCookie returns a cookie with the settings of the server. A negative maxAge deletes it.
func (sa *SessionAuthenticator) NewCookie(name string, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     sa.Path,
		MaxAge:   maxAge,
		Secure:   sa.SecureCookies,
		HttpOnly: name != XSRFCookieName, // the web app sends it back in a header
		SameSite: http.SameSiteLaxMode,
	}
}

// GenAuthCookies generate the cookies that open a session for the user
func (sa *SessionAuthenticator) GenAuthCookies(user *User) (sessionCookie *http.Cookie, xsrfCookie *http.Cookie, err error) {
	xsrfToken, err := uuid.NewV4()
	if err != nil {
		return nil, nil, fmt.Errorf("unable to generate xsrf token")
	}

	session := &Session{
		UserID:    user.ID,
		XSRFToken: xsrfToken.String(),
		CreatedAt: time.Now().Unix(),
		Digest:    user.SessionDigest(),
	}
	value, err := jwt.NewWithClaims(jwt.SigningMethodHS512, session).SignedString([]byte(sa.SignatureKey))
	if err != nil {
		return nil, nil, fmt.Errorf("unable to sign session cookie : %s", err)
	}

	return sa.NewCookie(SessionCookieName, value, sa.SessionTimeout), sa.NewCookie(XSRFCookieName, session.XSRFToken, sa.SessionTimeout), nil
}

// getSignatureKey return the key to verify a jwt, after checking its signing algorithm
func (sa *SessionAuthenticator) getSignatureKey(t *jwt.Token) (any, error) {
	if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
		return nil, fmt.Errorf("unexpected signing method : %v", t.Header["alg"])
	}

	return []byte(sa.SignatureKey), nil
}

// ParseSessionCookie parse and validate the session cookie
// The caller must check that the digest still matches the user
func (sa *SessionAuthenticator) ParseSessionCookie(value string) (session *Session, err error) {
	session = &Session{}
	_, err = jwt.ParseWithClaims(value, session, sa.getSignatureKey)
	if err != nil {
		return nil, err
	}

	// Sessions opened before Plik 1.5 don't have a digest. Logging in again
	// also saves the permanent ID of GitHub and Google users.
	if session.UserID == "" || session.XSRFToken == "" || session.Digest == "" {
		return nil, fmt.Errorf("incomplete session cookie")
	}

	// It's better to not trust MaxAge too much as it's based on client time
	// This also ends the old sessions when SessionTimeout gets shorter
	if time.Now().After(time.Unix(session.CreatedAt, 0).Add(time.Duration(sa.SessionTimeout) * time.Second)) {
		return nil, fmt.Errorf("session timeout")
	}

	return session, nil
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

	return sa.NewCookie(unlockCookieName(upload), value, int(unlockTimeout.Seconds())), nil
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
func (sa *SessionAuthenticator) Logout(resp http.ResponseWriter) {
	http.SetCookie(resp, sa.NewCookie(SessionCookieName, "", -1))
	http.SetCookie(resp, sa.NewCookie(XSRFCookieName, "", -1))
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
