package handlers

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

func TestUnlockUpload(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	upload := &common.Upload{ID: "upload"}
	ctx.SetUpload(upload)

	req := httptest.NewRequest("POST", "/upload/upload/unlock", nil)
	rr := ctx.NewRecorder(req)
	UnlockUpload(ctx, rr, req)
	context.TestOK(t, rr)

	cookies := rr.Result().Cookies()
	require.Len(t, cookies, 1, "missing cookie")
	req.AddCookie(cookies[0])
	require.True(t, ctx.GetAuthenticator().CheckUnlockCookie(req, upload), "invalid cookie")
}
