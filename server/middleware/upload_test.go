package middleware

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/root-gg/utils"
	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

func TestUploadNoUploadID(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	context.TestMissingParameter(t, rr, "upload id")
}

func TestUploadNoUpload(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	// Fake gorilla/mux vars
	vars := map[string]string{
		"uploadID": "uploadID",
	}
	req = mux.SetURLVars(req, vars)

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	context.TestNotFound(t, rr, "upload uploadID not found")
}

func TestUpload(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	upload := &common.Upload{}
	upload.InitializeForTests()

	err := ctx.GetMetadataBackend().CreateUpload(upload)
	require.NoError(t, err, "Unable to create upload")

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	// Fake gorilla/mux vars
	vars := map[string]string{
		"uploadID": upload.ID,
	}
	req = mux.SetURLVars(req, vars)

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code, "invalid handler response status code")
	require.NotNil(t, ctx.GetUpload(), "missin upload in context")
	require.Equal(t, upload.ID, ctx.GetUpload().ID, "invalid upload from context")
}

func TestUploadExpired(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	upload := &common.Upload{}
	upload.InitializeForTests()
	deadline := time.Now().Add(-10 * time.Minute)
	upload.ExpireAt = &deadline

	err := ctx.GetMetadataBackend().CreateUpload(upload)
	require.NoError(t, err, "Unable to create upload")

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	// Fake gorilla/mux vars
	vars := map[string]string{
		"uploadID": upload.ID,
	}
	req = mux.SetURLVars(req, vars)

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	context.TestNotFound(t, rr, "upload "+upload.ID+" has expired")
}

func TestUploadExtendTTL(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	ctx.GetConfig().FeatureExtendTTL = common.FeatureEnabled

	upload := &common.Upload{}
	upload.ExtendTTL = true
	upload.TTL = 1
	upload.InitializeForTests()

	err := ctx.GetMetadataBackend().CreateUpload(upload)
	require.NoError(t, err, "Unable to create upload")

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	// Fake gorilla/mux vars
	vars := map[string]string{
		"uploadID": upload.ID,
	}

	for range 4 {
		req = mux.SetURLVars(req, vars)
		rr := ctx.NewRecorder(req)
		Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)
		time.Sleep(500 * time.Millisecond)
	}

	time.Sleep(time.Second)

	req = mux.SetURLVars(req, vars)
	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)
	context.TestNotFound(t, rr, "upload "+upload.ID+" has expired")
}

func TestUploadExtendTTLExpiredUpload(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	ctx.GetConfig().FeatureExtendTTL = common.FeatureEnabled

	upload := &common.Upload{}
	upload.ExtendTTL = true
	upload.InitializeForTests()
	deadline := time.Now().Add(-10 * time.Minute)
	upload.ExpireAt = &deadline

	err := ctx.GetMetadataBackend().CreateUpload(upload)
	require.NoError(t, err, "Unable to create upload")

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	// Fake gorilla/mux vars
	vars := map[string]string{
		"uploadID": upload.ID,
	}
	req = mux.SetURLVars(req, vars)

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	context.TestNotFound(t, rr, "upload "+upload.ID+" has expired")
}

func TestUploadToken(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	upload := &common.Upload{}
	upload.InitializeForTests()
	upload.UploadToken = "token"

	err := ctx.GetMetadataBackend().CreateUpload(upload)
	require.NoError(t, err, "Unable to create upload")

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	// Fake gorilla/mux vars
	vars := map[string]string{
		"uploadID": upload.ID,
	}
	req = mux.SetURLVars(req, vars)

	req.Header.Set("X-UploadToken", upload.UploadToken)

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code, "invalid handler response status code")
	require.NotNil(t, ctx.GetUpload(), "invalid upload from context")
	require.Equal(t, upload.Token, ctx.GetUpload().Token, "invalid upload from context")
	require.True(t, ctx.GetUpload().IsAdmin, "invalid upload admin status")
}

func TestUploadUser(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled

	user := &common.User{}
	user.ID = "user"
	ctx.SetUser(user)

	upload := &common.Upload{}
	upload.InitializeForTests()
	upload.User = user.ID

	err := ctx.GetMetadataBackend().CreateUpload(upload)
	require.NoError(t, err, "Unable to create upload")

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	// Fake gorilla/mux vars
	vars := map[string]string{
		"uploadID": upload.ID,
	}
	req = mux.SetURLVars(req, vars)

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code, "invalid handler response status code")
	require.NotNil(t, ctx.GetUpload(), "invalid upload from context")
	require.Equal(t, upload.User, ctx.GetUpload().User, "invalid upload from context")
	require.True(t, ctx.GetUpload().IsAdmin, "invalid upload admin status")
}

func TestUploadUserToken(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled

	token := common.NewToken()
	ctx.SetToken(token)

	upload := &common.Upload{}
	upload.InitializeForTests()
	upload.Token = token.Token

	err := ctx.GetMetadataBackend().CreateUpload(upload)
	require.NoError(t, err, "Unable to create upload")

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	// Fake gorilla/mux vars
	vars := map[string]string{
		"uploadID": upload.ID,
	}
	req = mux.SetURLVars(req, vars)

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code, "invalid handler response status code")
	require.NotNil(t, upload, ctx.GetUpload(), "invalid upload from context")
	require.Equal(t, upload.User, ctx.GetUpload().User, "invalid upload from context")
	require.True(t, ctx.GetUpload().IsAdmin, "invalid upload admin status")
}

func TestUploadUserAdmin(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled

	user := &common.User{}
	user.ID = "user"
	user.IsAdmin = true
	ctx.SetUser(user)

	upload := &common.Upload{}
	upload.InitializeForTests()

	err := ctx.GetMetadataBackend().CreateUpload(upload)
	require.NoError(t, err, "Unable to create upload")

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	// Fake gorilla/mux vars
	vars := map[string]string{
		"uploadID": upload.ID,
	}
	req = mux.SetURLVars(req, vars)

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code, "invalid handler response status code")
	require.NotNil(t, ctx.GetUpload(), "invalid upload from context")
	require.Equal(t, upload.User, ctx.GetUpload().User, "invalid upload from context")
	require.True(t, ctx.GetUpload().IsAdmin, "invalid upload admin status")
	require.True(t, ctx.IsAdmin(), "invalid admin status")
}

func TestUploadPasswordMissingHeader(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled

	upload := &common.Upload{}
	upload.ProtectedByPassword = true
	upload.InitializeForTests()

	err := ctx.GetMetadataBackend().CreateUpload(upload)
	require.NoError(t, err, "Unable to create upload")

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	// Fake gorilla/mux vars
	vars := map[string]string{
		"uploadID": upload.ID,
	}
	req = mux.SetURLVars(req, vars)

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	context.TestUnauthorized(t, rr, "please provide valid credentials to access this upload")
}

func TestUploadPasswordInvalidPassword(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled

	upload := &common.Upload{}
	upload.ProtectedByPassword = true
	upload.InitializeForTests()

	err := ctx.GetMetadataBackend().CreateUpload(upload)
	require.NoError(t, err, "Unable to create upload")

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	// Fake gorilla/mux vars
	vars := map[string]string{
		"uploadID": upload.ID,
	}
	req = mux.SetURLVars(req, vars)

	req.SetBasicAuth("login", "invalid password")

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	context.TestUnauthorized(t, rr, "please provide valid credentials to access this upload")
}

func TestUploadPassword(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled

	upload := &common.Upload{}
	upload.ProtectedByPassword = true
	upload.Login = "login"
	upload.InitializeForTests()

	// Hash credentials with bcrypt(sha256) (new upload path)
	var err error
	upload.Password, err = common.HashUploadPassword("login", "password")
	require.NoError(t, err, "unable to hash upload credentials")

	err = ctx.GetMetadataBackend().CreateUpload(upload)
	require.NoError(t, err, "Unable to create upload")

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	// Fake gorilla/mux vars
	vars := map[string]string{
		"uploadID": upload.ID,
	}
	req = mux.SetURLVars(req, vars)

	// The password is enough, whatever the login
	req.SetBasicAuth("another login", "password")

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code, "invalid handler response status code")
	require.NotNil(t, ctx.GetUpload(), "missing upload from context")
	require.Equal(t, upload.ID, ctx.GetUpload().ID, "invalid upload from context")
	require.False(t, upload.IsAdmin, "invalid upload admin status")
}

func TestUploadPasswordLegacyMD5(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled

	upload := &common.Upload{}
	upload.ProtectedByPassword = true
	upload.Login = "login"
	upload.InitializeForTests()

	// Simulate legacy MD5 hash (old uploads)
	b64str := base64.StdEncoding.EncodeToString([]byte("login:password"))
	var err error
	upload.Password, err = utils.Md5sum(b64str)
	require.NoError(t, err, "unable to md5sum upload credentials")

	err = ctx.GetMetadataBackend().CreateUpload(upload)
	require.NoError(t, err, "Unable to create upload")

	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	vars := map[string]string{
		"uploadID": upload.ID,
	}
	req = mux.SetURLVars(req, vars)

	// The password is enough, whatever the login
	req.SetBasicAuth("another login", "password")

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code, "invalid handler response status code")
	require.NotNil(t, ctx.GetUpload(), "missing upload from context")
	require.Equal(t, upload.ID, ctx.GetUpload().ID, "invalid upload from context")
}

func TestUploadUnlockCookie(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	upload := createProtectedUpload(t, ctx)

	for _, method := range []string{"GET", "HEAD", "DELETE"} {
		req := httptest.NewRequest(method, "/", nil)
		req = mux.SetURLVars(req, map[string]string{"uploadID": upload.ID})
		addUnlockCookie(t, ctx, req, upload)
		req.SetBasicAuth("proxy", "login") // The browser sends the login of a proxy to Plik too

		rr := ctx.NewRecorder(req)
		Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)
		context.TestOK(t, rr)
		require.False(t, ctx.GetUpload().IsAdmin, "the cookie must not give admin access")
		require.Equal(t, "private", rr.Header().Get("Cache-Control"), "a CDN could keep the file")
	}
}

// openDirectLink opens the direct link of a protected file without its password
func openDirectLink(t *testing.T, config *common.Configuration, header string, value string) *httptest.ResponseRecorder {
	ctx := newTestingContext(config)
	upload := createProtectedUpload(t, ctx)

	req := httptest.NewRequest("GET", "/file/upload/file/name?dl=1", nil)
	req = mux.SetURLVars(req, map[string]string{"uploadID": upload.ID})
	req.Header.Set(header, value)

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)
	return rr
}

func TestUploadAskPassword(t *testing.T) {
	config := common.NewConfiguration()

	webapp := openDirectLink(t, config, "X-ClientApp", "web_client")
	require.Equal(t, http.StatusUnauthorized, webapp.Code)
	require.Equal(t, "required", webapp.Header().Get("X-Plik-Password"))
	require.Empty(t, webapp.Header().Get("WWW-Authenticate"), "the browser would show its pop-up")

	browser := openDirectLink(t, config, "Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
	require.Equal(t, http.StatusSeeOther, browser.Code)
	require.Contains(t, browser.Header().Get("Location"), "&download=%2Ffile%2Fupload%2Ffile%2Fname%3Fdl%3D1")
	require.Empty(t, browser.Header().Get("WWW-Authenticate"), "the browser would show its pop-up")

	curl := openDirectLink(t, config, "Accept", "*/*")
	require.Equal(t, http.StatusUnauthorized, curl.Code)
	require.NotEmpty(t, curl.Header().Get("WWW-Authenticate"))

	java := openDirectLink(t, config, "Accept", "text/html, image/gif, image/jpeg, */*; q=0.2")
	require.Equal(t, http.StatusUnauthorized, java.Code)
	require.NotEmpty(t, java.Header().Get("WWW-Authenticate"))
}

func TestUploadAskPasswordWithoutForm(t *testing.T) {
	noWebInterface := common.NewConfiguration()
	noWebInterface.NoWebInterface = true
	downloadDomain := common.NewConfiguration()
	downloadDomain.DownloadDomain = "https://dl.plik.example.com"

	for _, config := range []*common.Configuration{noWebInterface, downloadDomain} {
		browser := openDirectLink(t, config, "Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
		require.Equal(t, http.StatusUnauthorized, browser.Code)
		require.NotEmpty(t, browser.Header().Get("WWW-Authenticate"))

		webapp := openDirectLink(t, config, "X-ClientApp", "web_client")
		require.Equal(t, http.StatusUnauthorized, webapp.Code)
		require.NotEmpty(t, webapp.Header().Get("WWW-Authenticate"))
	}
}
