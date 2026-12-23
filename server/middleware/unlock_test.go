package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// createProtectedUpload creates an upload with the password "secret"
func createProtectedUpload(t *testing.T, ctx *context.Context) *common.Upload {
	upload := &common.Upload{ProtectedByPassword: true, Login: "plik", UploadToken: "token"}
	upload.InitializeForTests()

	var err error
	upload.Password, err = common.HashUploadPassword(upload.Login, "secret")
	require.NoError(t, err, "unable to hash password")
	require.NoError(t, ctx.GetMetadataBackend().CreateUpload(upload), "unable to create upload")
	return upload
}

func addUnlockCookie(t *testing.T, ctx *context.Context, req *http.Request, upload *common.Upload) {
	cookie, err := ctx.GetAuthenticator().GenUnlockCookie(upload)
	require.NoError(t, err, "unable to generate cookie")
	req.AddCookie(cookie)
}

func TestUnlockPassword(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	upload := createProtectedUpload(t, ctx)

	for name, test := range map[string]struct {
		body   string
		token  string
		status int
	}{
		"password":       {body: `{"password":"secret"}`, status: http.StatusOK},
		"wrong password": {body: `{"password":"wrong"}`, status: http.StatusUnauthorized},
		"no password":    {body: `{}`, status: http.StatusUnauthorized},
		"invalid body":   {body: `secret`, status: http.StatusBadRequest},
		"token":          {token: "token", status: http.StatusOK},
		"wrong token":    {token: "wrong", status: http.StatusUnauthorized},
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/upload/"+upload.ID+"/unlock", strings.NewReader(test.body))
			req = mux.SetURLVars(req, map[string]string{"uploadID": upload.ID})
			if test.token != "" {
				req.Header.Set("X-UploadToken", test.token)
			}

			// A valid cookie isn't enough, nor the login of a proxy in front of Plik
			addUnlockCookie(t, ctx, req, upload)
			req.SetBasicAuth("proxy", "login")

			rr := ctx.NewRecorder(req)
			UnlockPassword(ctx, Upload(ctx, common.DummyHandler)).ServeHTTP(rr, req)
			require.Equal(t, test.status, rr.Code, "invalid status code")
		})
	}
}
