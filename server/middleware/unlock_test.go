package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
	"github.com/stretchr/testify/require"
)

func TestUnlock(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	ctx.SetAuthenticator(&common.SessionAuthenticator{SignatureKey: "test-key"})
	ctx.GetConfig().AssumeHTTPS = true
	u := &common.Upload{ProtectedByPassword: true, Login: "plik"}
	u.InitializeForTests()
	u.UploadToken = "upload-token"
	var err error
	u.Password, err = common.HashUploadPassword("plik", "demo")
	require.NoError(t, err)
	require.NoError(t, ctx.GetMetadataBackend().CreateUpload(u))
	request := func(method, path, mode, body string, c *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r = mux.SetURLVars(r, map[string]string{"uploadID": u.ID})
		if c != nil {
			r.AddCookie(c)
		}
		if mode == "web" || mode == "foreign" || mode == "uploader" {
			r.Header.Set("X-ClientApp", "web_client")
			r.Header.Set("Sec-Fetch-Site", "same-origin")
			switch mode {
			case "foreign":
				r.Header.Set("Sec-Fetch-Site", "cross-site")
			case "uploader":
				r.Header.Set("X-UploadToken", body)
			}
		} else if mode == "navigate" {
			r.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
		}
		rr := ctx.NewRecorder(r)
		h := Upload(ctx, common.DummyHandler)
		if path == "/unlock" {
			grant := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { Unlock(ctx, w, r) })
			h = UnlockCredentials(ctx, Upload(ctx, grant))
		}
		h.ServeHTTP(rr, r)
		return rr
	}
	file := "/file/" + u.ID + "/test/report.zip?dl=1"
	direct := request("GET", file, "navigate", "", nil)
	require.Equal(t, 303, direct.Code)
	require.Contains(t, direct.Header().Get("Location"), "download=%2Ffile%2F")
	require.Empty(t, direct.Header().Get("WWW-Authenticate"))
	locked := request("GET", "/upload", "web", "", nil)
	require.Equal(t, 401, locked.Code)
	require.Empty(t, locked.Header().Get("WWW-Authenticate"))
	require.Equal(t, "required", locked.Header().Get("X-Plik-Password"))
	ctx.GetConfig().DownloadDomain = "https://downloads.example.org"
	require.NotEmpty(t, request("GET", file, "navigate", "", nil).Header().Get("WWW-Authenticate"))
	require.NotEmpty(t, request("GET", "/upload", "web", "", nil).Header().Get("WWW-Authenticate"))
	ctx.GetConfig().DownloadDomain = ""
	ctx.GetConfig().NoWebInterface = true
	require.NotEmpty(t, request("GET", file, "navigate", "", nil).Header().Get("WWW-Authenticate"))
	ctx.GetConfig().NoWebInterface = false
	require.NotEmpty(t, request("GET", file, "cli", "", nil).Header().Get("WWW-Authenticate"))
	body := `{"password":"demo"}`
	require.Equal(t, 403, request("POST", "/unlock", "foreign", body, nil).Code)
	bad := request("POST", "/unlock", "web", `{"password":"wrong"}`, nil)
	require.Equal(t, 401, bad.Code)
	require.Empty(t, bad.Result().Cookies())
	success := request("POST", "/unlock", "web", body, nil)
	require.Equal(t, 204, success.Code)
	cookies := success.Result().Cookies()
	require.Len(t, cookies, 1)
	c := cookies[0]
	require.True(t, c.HttpOnly && c.Secure && c.SameSite == http.SameSiteLaxMode)
	require.True(t, c.Expires.After(time.Now()) && !c.Expires.After(time.Now().Add(unlockLifetime)))
	for _, route := range []string{file, "/archive/" + u.ID + "/archive.zip", "/upload"} {
		opened := request("GET", route, "web", "", c)
		require.Equal(t, 200, opened.Code)
		require.Equal(t, "private", opened.Header().Get("Cache-Control"))
		require.False(t, ctx.GetUpload().IsAdmin)
	}
	require.Equal(t, 200, request("DELETE", "/upload", "web", "", c).Code)
	require.Equal(t, 401, request("POST", "/unlock", "web", `{"password":"wrong"}`, c).Code)
	require.Equal(t, 200, request("HEAD", file, "web", "", c).Code)
	require.Equal(t, 401, request("POST", file, "web", "", c).Code)
	ctx.SetAuthenticator(&common.SessionAuthenticator{SignatureKey: "another-key"})
	require.Equal(t, 401, request("GET", file, "web", "", c).Code)
	ctx.SetAuthenticator(&common.SessionAuthenticator{SignatureKey: "test-key"})
	require.Equal(t, 200, request("GET", file, "web", "", c).Code)
	require.Empty(t, request("POST", "/unlock", "uploader", "wrong token", nil).Result().Cookies())
	uploader := request("POST", "/unlock", "uploader", "upload-token", nil).Result().Cookies()
	require.Len(t, uploader, 1)
	require.Equal(t, 200, request("GET", file, "navigate", "", uploader[0]).Code)
	require.False(t, ctx.GetUpload().IsAdmin)
	expireAt := time.Now().Add(time.Hour)
	u.ExpireAt = &expireAt
	require.NoError(t, ctx.GetMetadataBackend().UpdateUploadExpirationDate(u))
	short := request("POST", "/unlock", "web", body, nil).Result().Cookies()
	require.Len(t, short, 1)
	require.WithinDuration(t, expireAt, short[0].Expires, time.Second)
	c.Value += "x"
	require.Equal(t, 401, request("GET", file, "web", "", c).Code)
}

// The browser sends the login of a proxy to Plik too
func TestUnlockBehindProxyWithLogin(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	ctx.SetAuthenticator(&common.SessionAuthenticator{SignatureKey: "test-key"})
	u := &common.Upload{ProtectedByPassword: true}
	u.InitializeForTests()
	require.NoError(t, ctx.GetMetadataBackend().CreateUpload(u))
	rr := httptest.NewRecorder()
	ctx.SetUpload(u)
	Unlock(ctx, rr, httptest.NewRequest("POST", "/unlock", nil))

	r := httptest.NewRequest("GET", "/upload", nil)
	r = mux.SetURLVars(r, map[string]string{"uploadID": u.ID})
	r.AddCookie(rr.Result().Cookies()[0])
	r.SetBasicAuth("proxy", "login")
	rr = ctx.NewRecorder(r)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, r)
	require.Equal(t, 200, rr.Code)
}

func TestUnlockCookieBoundToUploadAndDeadline(t *testing.T) {
	ctx := &context.Context{}
	ctx.SetConfig(common.NewConfiguration())
	ctx.SetAuthenticator(&common.SessionAuthenticator{SignatureKey: "test-key"})
	u := &common.Upload{ID: "first", Password: "hash"}
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: unlockCookieName(u), Value: "1." + unlockSignature(ctx, u, "1")})
	require.False(t, isUnlocked(ctx, r, u))
	other := &common.Upload{ID: "second", Password: u.Password}
	require.NotEqual(t, unlockSignature(ctx, u, "123"), unlockSignature(ctx, other, "123"))
}
