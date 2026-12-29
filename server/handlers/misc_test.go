package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
	data_test "github.com/root-gg/plik/server/data/testing"
	"github.com/root-gg/plik/server/metadata"
	"github.com/root-gg/plik/server/middleware"
)

func newTestingContext(config *common.Configuration) (ctx *context.Context) {
	ctx = &context.Context{}
	config.Debug = true
	ctx.SetConfig(config)
	ctx.SetLogger(config.NewLogger())
	ctx.SetWhitelisted(true)
	ctx.SetDataBackend(data_test.NewBackend())
	ctx.SetStreamBackend(data_test.NewBackend())
	ctx.SetAuthenticator(&common.SessionAuthenticator{SignatureKey: "sigkey"})

	metadataBackendConfig := &metadata.Config{Driver: "sqlite3", ConnectionString: "/tmp/plik.test.db", EraseFirst: true}
	metadataBackend, err := metadata.NewBackend(metadataBackendConfig, config.NewLogger())
	if err != nil {
		panic(fmt.Errorf("unable to initialize metadata backend : %s", err))
	}
	ctx.SetMetadataBackend(metadataBackend)

	return ctx
}

func TestGetVersion(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	req, err := http.NewRequest("GET", "/version", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GetVersion(ctx, rr, req)

	// Check the status code is what we expect.
	context.TestOK(t, rr)

	respBody, err := io.ReadAll(rr.Body)
	require.NoError(t, err, "unable to read response body")

	var result *common.BuildInfo
	err = json.Unmarshal(respBody, &result)
	require.NoError(t, err, "unable to unmarshal response body")

	// Non-admin: BuildInfo is sanitized — version is kept, build metadata is stripped
	require.NotEmpty(t, result.Version, "build info version should be present")
	require.Empty(t, result.GoVersion, "build info GoVersion should be sanitized")
	require.Empty(t, result.GitFullRevision, "build info GitFullRevision should be sanitized")
	require.Empty(t, result.GitShortRevision, "build info GitShortRevision should be sanitized")
	require.Zero(t, result.Date, "build info Date should be sanitized")
	require.False(t, result.IsMint, "build info IsMint should be sanitized")
	require.False(t, result.IsRelease, "build info IsRelease should be sanitized")
	require.Empty(t, result.Host, "build info Host should be sanitized")
	require.Empty(t, result.User, "build info User should be sanitized")
}

func TestGetVersionAdmin(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	user := common.NewUser(common.ProviderLocal, "admin")
	user.IsAdmin = true
	ctx.SetUser(user)

	req, err := http.NewRequest("GET", "/version", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GetVersion(ctx, rr, req)

	context.TestOK(t, rr)

	respBody, err := io.ReadAll(rr.Body)
	require.NoError(t, err, "unable to read response body")

	var result *common.BuildInfo
	err = json.Unmarshal(respBody, &result)
	require.NoError(t, err, "unable to unmarshal response body")

	// Admin: BuildInfo is NOT sanitized — response matches the raw build info
	require.NotEmpty(t, result.Version, "build info version should be present")

	// Compare against unsanitized build info to confirm nothing was stripped
	expected := common.GetBuildInfo()
	require.Equal(t, expected.GoVersion, result.GoVersion, "admin should see GoVersion")
	require.Equal(t, expected.IsRelease, result.IsRelease, "admin should see IsRelease")
	require.Equal(t, expected.IsMint, result.IsMint, "admin should see IsMint")
	require.Equal(t, expected.Date, result.Date, "admin should see Date")
	require.Equal(t, expected.Host, result.Host, "admin should see Host")
	require.Equal(t, expected.User, result.User, "admin should see User")
	require.Equal(t, expected.GitShortRevision, result.GitShortRevision, "admin should see GitShortRevision")
	require.Equal(t, expected.GitFullRevision, result.GitFullRevision, "admin should see GitFullRevision")
}

func TestGetConfiguration(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	req, err := http.NewRequest("GET", "/version", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GetConfiguration(ctx, rr, req)

	// Check the status code is what we expect.
	context.TestOK(t, rr)

	respBody, err := io.ReadAll(rr.Body)
	require.NoError(t, err, "unable to read response body")

	var result *common.Configuration
	err = json.Unmarshal(respBody, &result)
	require.NoError(t, err, "unable to unmarshal response body")
}

func TestGetQrCode(t *testing.T) {
	for _, test := range []struct {
		name     string
		params   string
		expected int // Width of the image
		err      string
	}{
		{"default size", "", 250, ""},
		{"size", "&size=100", 100, ""},
		{"too big", "&size=10000", 0, "QRCode size must be lower than 1000"},
		{"negative", "&size=-1", 0, "QRCode size must be positive"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := newTestingContext(common.NewConfiguration())
			req, err := http.NewRequest("GET", "/qrcode?url="+url.QueryEscape("https://root.gg")+test.params, nil)
			require.NoError(t, err, "unable to create new request")

			rr := ctx.NewRecorder(req)
			GetQrCode(ctx, rr, req)
			if test.err != "" {
				context.TestBadRequest(t, rr, test.err)
				return
			}
			context.TestOK(t, rr)
			require.Equal(t, "image/png", rr.Header().Get("Content-Type"))
			image, err := png.DecodeConfig(rr.Body)
			require.NoError(t, err)
			require.Equal(t, test.expected, image.Width)
		})
	}
}

func TestLogout(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	req, err := http.NewRequest("GET", "/logout", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	Logout(ctx, rr, req)
	context.TestOK(t, rr)

	cookies := rr.Result().Cookies()
	require.Len(t, cookies, 2, "missing session or xsrf cookie")
	for _, cookie := range cookies {
		require.Negative(t, cookie.MaxAge, "cookie %s not deleted", cookie.Name)
	}
}

func TestGetRedirectionURL(t *testing.T) {
	for _, test := range []struct {
		name       string
		plikDomain string
		path       string
		referer    string
		expected   string
		err        string
	}{
		{name: "no referer", err: "missing referer header"},
		{name: "invalid referer", referer: ":::foo:::", err: "invalid referer header"},
		{name: "referer", referer: "https://plik.example.com", expected: "https://plik.example.com/callback"},
		{name: "referer with a slash", referer: "https://plik.example.com/", expected: "https://plik.example.com/callback"},
		{name: "referer and path", path: "/path", referer: "https://plik.example.com", expected: "https://plik.example.com/path/callback"},
		{name: "referer with a slash and path", path: "/path", referer: "https://plik.example.com/", expected: "https://plik.example.com/path/callback"},
		{name: "PlikDomain", plikDomain: "https://plik.example.com", expected: "https://plik.example.com/callback"},
		{name: "PlikDomain and path", plikDomain: "https://plik.example.com", path: "/sub", expected: "https://plik.example.com/sub/callback"},
	} {
		t.Run(test.name, func(t *testing.T) {
			config := common.NewConfiguration()
			config.PlikDomain = test.plikDomain
			config.Path = test.path
			require.NoError(t, config.Initialize())
			ctx := newTestingContext(config)

			req, err := http.NewRequest("GET", "/auth", nil)
			require.NoError(t, err, "unable to create new request")
			req.Header.Set("referer", test.referer)
			ctx.SetReq(req)

			redirectURL, err := getRedirectURL(ctx, "/callback")
			if test.err != "" {
				common.RequireError(t, err, test.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.expected, redirectURL)
		})
	}
}

func TestCheckDownloadDomain(t *testing.T) {
	config := common.NewConfiguration()
	config.DownloadDomain = "https://plik.root.gg"
	config.DownloadDomainAlias = []string{"https://dl.root.gg"}
	require.NoError(t, config.Initialize())

	ctx := newTestingContext(config)

	req, err := http.NewRequest("GET", "/files/my.file", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	req.Host = "plik.root.gg"
	rr := ctx.NewRecorder(req)
	checkDownloadDomain(ctx)
	context.TestOK(t, rr)

	req.Host = "dl.root.gg"
	rr = ctx.NewRecorder(req)
	checkDownloadDomain(ctx)
	context.TestOK(t, rr)

	req.Host = "invalid.domain"
	rr = ctx.NewRecorder(req)
	checkDownloadDomain(ctx)
	context.TestBadRequest(t, rr, "Invalid download domain invalid.domain")
}

func TestCORSHeaders(t *testing.T) {
	config := common.NewConfiguration()
	config.PlikDomain = "https://plik.root.gg"
	config.DownloadDomain = "https://dl.plik.root.gg"
	require.NoError(t, config.Initialize())

	ctx := newTestingContext(config)

	data := "data"
	upload := &common.Upload{}
	file := upload.NewFile()
	file.Name = "file"
	file.Status = common.FileUploaded
	createTestUpload(t, ctx, upload)

	err := createTestFile(ctx, file, bytes.NewBuffer([]byte(data)))
	require.NoError(t, err, "unable to create test file")

	ctx.SetUpload(upload)
	ctx.SetFile(file)

	// Request with Origin header → should get CORS headers
	req, err := http.NewRequest("GET", "/file/"+upload.ID+"/"+file.ID+"/"+file.Name, bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")
	req.Host = "dl.plik.root.gg"
	req.Header.Set("Origin", "https://plik.root.gg")

	rr := ctx.NewRecorder(req)
	GetFile(ctx, rr, req)
	context.TestOK(t, rr)

	require.Equal(t, "https://plik.root.gg", rr.Header().Get("Access-Control-Allow-Origin"))

	// Request without Origin header → should NOT get CORS headers
	req, err = http.NewRequest("GET", "/file/"+upload.ID+"/"+file.ID+"/"+file.Name, bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")
	req.Host = "dl.plik.root.gg"

	rr = ctx.NewRecorder(req)
	GetFile(ctx, rr, req)
	context.TestOK(t, rr)

	require.Empty(t, rr.Header().Get("Access-Control-Allow-Origin"))
}

func TestCORSPreflight(t *testing.T) {
	config := common.NewConfiguration()
	config.PlikDomain = "https://plik.root.gg"
	config.DownloadDomain = "https://dl.plik.root.gg"
	require.NoError(t, config.Initialize())

	ctx := newTestingContext(config)

	req, err := http.NewRequest("OPTIONS", "/file/uploadID/fileID/filename", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")
	req.Host = "dl.plik.root.gg"
	req.Header.Set("Origin", "https://plik.root.gg")

	// The middleware should short-circuit without needing upload/file in context
	nextCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})

	rr := ctx.NewRecorder(req)
	middleware.CORSPreflight(ctx, next).ServeHTTP(rr, req)

	require.False(t, nextCalled, "middleware should short-circuit OPTIONS requests")
	require.Equal(t, http.StatusNoContent, rr.Code)
	require.Equal(t, "https://plik.root.gg", rr.Header().Get("Access-Control-Allow-Origin"))
	require.Contains(t, rr.Header().Get("Access-Control-Allow-Methods"), "GET")
	require.Equal(t, "X-UploadToken", rr.Header().Get("Access-Control-Allow-Headers"))
}

func TestHealth(t *testing.T) {
	config := common.NewConfiguration()
	require.NoError(t, config.Initialize())

	req, err := http.NewRequest("GET", "/health", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	ctx := newTestingContext(config)
	rr := ctx.NewRecorder(req)
	Health(ctx, rr, req)
	context.TestOK(t, rr)
}

func TestCountDownload(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	tests := []struct {
		name    string
		method  string
		query   string
		header  [2]string
		counted bool
	}{
		{name: "download", method: "GET", counted: true},
		{name: "range request", method: "GET", header: [2]string{"Range", "bytes=0-"}},
		{name: "preview", method: "GET", query: "?preview=1"},
		{name: "link preview bot", method: "GET", header: [2]string{"User-Agent", "Slackbot 1.0"}},
		{name: "HEAD", method: "HEAD"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			upload := &common.Upload{}
			file := upload.NewFile()
			file.Name = "file"
			file.Status = common.FileUploaded
			createTestUpload(t, ctx, upload)
			require.NoError(t, createTestFile(ctx, file, bytes.NewBufferString("data")), "unable to create test file")
			ctx.SetUpload(upload)
			ctx.SetFile(file)

			req, err := http.NewRequest(tt.method, "/file"+tt.query, nil)
			require.NoError(t, err, "unable to create new request")
			if tt.header[0] != "" {
				req.Header.Set(tt.header[0], tt.header[1])
			}
			GetFile(ctx, ctx.NewRecorder(req), req)

			result, err := ctx.GetMetadataBackend().GetFile(file.ID)
			require.NoError(t, err, "unable to get file")
			require.Equal(t, tt.counted, result.Downloads == 1, "invalid downloads %d", result.Downloads)
		})
	}

	expected := &common.DailyStats{Day: time.Now().UTC().Format(time.DateOnly), Downloads: 1}
	stats, err := ctx.GetMetadataBackend().GetDailyStatistics()
	require.NoError(t, err, "unable to get daily statistics")
	require.Equal(t, []*common.DailyStats{expected}, stats, "invalid daily statistics")
}
