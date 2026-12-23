package middleware

import (
	"bytes"
	"encoding/base64"
	"net/http"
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

func TestUploadPasswordInvalidHeader(t *testing.T) {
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

	req.Header.Set("Authorization", "invalid_header")

	rr := ctx.NewRecorder(req)
	Upload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	context.TestUnauthorized(t, rr, "please provide valid credentials to access this upload")
}

func TestUploadPasswordInvalidScheme(t *testing.T) {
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

	req.Header.Set("Authorization", "invalid_scheme invalid_creds")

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
