package middleware

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// Use the shared server key with a distinct purpose. Changing the password
// invalidates existing cookies without storing per-recipient state.
func recipientKey(ctx *context.Context) []byte {
	auth := ctx.GetAuthenticatorSafe()
	if auth == nil || auth.SignatureKey == "" {
		return nil
	}
	return []byte(auth.SignatureKey)
}

func supportsRecipientForm(ctx *context.Context) bool {
	cfg := ctx.GetConfig()
	return !cfg.NoWebInterface && cfg.DownloadDomain == "" && len(cfg.DownloadDomainAlias) == 0 && len(recipientKey(ctx)) != 0
}

const recipientLifetime = 24 * time.Hour

func recipientCookieName(u *common.Upload) string { return "plik-read-" + u.ID }

func recipientSignature(ctx *context.Context, u *common.Upload, deadline string) string {
	mac := hmac.New(sha256.New, recipientKey(ctx))
	mac.Write([]byte("plik-read\x00" + u.ID + "\x00" + u.Password + "\x00" + deadline))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func hasReadSession(ctx *context.Context, r *http.Request, u *common.Upload) bool {
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || !supportsRecipientForm(ctx) || r.Header.Get("Authorization") != "" {
		return false
	}
	c, err := r.Cookie(recipientCookieName(u))
	if err != nil {
		return false
	}
	deadline, sig, ok := strings.Cut(c.Value, ".")
	expiry, err := strconv.ParseInt(deadline, 10, 64)
	return ok && err == nil && expiry > time.Now().Unix() && hmac.Equal([]byte(sig), []byte(recipientSignature(ctx, u, deadline)))
}

// Reuse Upload's password comparison (including legacy hashes). This route
// uses stdChain, so neither the owner's login nor an upload token may grant a session.
func RecipientCredentials(ctx *context.Context, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		site := r.Header.Get("Sec-Fetch-Site")
		if !supportsRecipientForm(ctx) || !common.IsPlikWebapp(r) || (site != "" && site != "same-origin") || r.Header.Get("X-UploadToken") != "" {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		var form struct{ Login, Password string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&form) != nil || form.Password == "" || strings.Contains(form.Login, ":") {
			http.Error(w, "Invalid input", http.StatusBadRequest)
			return
		}
		if form.Login == "" {
			form.Login = "plik"
		}
		check := r.Clone(r.Context())
		check.SetBasicAuth(form.Login, form.Password)
		next.ServeHTTP(w, check)
	})
}

// GrantReadSession follows Upload on the dedicated unlock route.
func GrantReadSession(ctx *context.Context, w http.ResponseWriter, r *http.Request) {
	u := ctx.GetUpload()
	if !u.ProtectedByPassword || u.IsAdmin {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	until := time.Now().Add(recipientLifetime)
	if u.ExpireAt != nil && u.ExpireAt.Before(until) {
		until = *u.ExpireAt
	}
	deadline := strconv.FormatInt(until.Unix(), 10)
	http.SetCookie(w, &http.Cookie{
		Name:     recipientCookieName(u),
		Value:    deadline + "." + recipientSignature(ctx, u, deadline),
		Path:     ctx.GetConfig().GetPath(),
		Secure:   ctx.GetConfig().AssumeHTTPS || r.TLS != nil,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  until,
	})
	w.WriteHeader(http.StatusNoContent)
}

// Keep Basic Auth for API clients, headless servers and separate download
// domains. A host-only cookie issued on the app domain cannot authorize those downloads.
func browserChallenge(ctx *context.Context, w http.ResponseWriter, r *http.Request, u *common.Upload) bool {
	if !supportsRecipientForm(ctx) {
		return false
	}
	if common.IsPlikWebapp(r) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Plik-Password", "required")
		http.Error(w, "Password required", http.StatusUnauthorized)
		return true
	}
	if r.Method != http.MethodGet || r.Header.Get("Sec-Fetch-Mode") != "navigate" {
		return false
	}
	q := url.Values{"id": {u.ID}}
	if !strings.HasPrefix(r.URL.Path, "/upload/") {
		// StripPrefix changes Path but leaves RequestURI intact.
		q.Set("download", r.RequestURI)
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, ctx.GetConfig().Path+"/#/?"+q.Encode(), http.StatusSeeOther)
	return true
}
