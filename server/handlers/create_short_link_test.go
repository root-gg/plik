package handlers

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

func TestCreateShortLink(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	upload := &common.Upload{IsAdmin: true}
	createTestUpload(t, ctx, upload)

	createShortLink := func() string {
		req, err := http.NewRequest("POST", "/upload/"+upload.ID+"/shortlink", nil)
		require.NoError(t, err)
		rr := ctx.NewRecorder(req)
		CreateShortLink(ctx, rr, req)
		context.TestOK(t, rr)

		result := &common.Upload{}
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), result))
		require.NotNil(t, result.ShortID)
		return *result.ShortID
	}

	shortID := createShortLink()
	found, err := ctx.GetMetadataBackend().GetUpload(shortID)
	require.NoError(t, err)
	require.NotNil(t, found, "the short link doesn't work")
	require.Equal(t, upload.ID, found.ID)

	ctx.SetUpload(found)
	found.IsAdmin = true
	require.Equal(t, shortID, createShortLink(), "a second call must not break the first short link")
}

func TestCreateShortLink_Refused(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	upload := &common.Upload{}
	createTestUpload(t, ctx, upload)
	req, err := http.NewRequest("POST", "/upload/"+upload.ID+"/shortlink", nil)
	require.NoError(t, err)

	rr := ctx.NewRecorder(req)
	CreateShortLink(ctx, rr, req)
	context.TestForbidden(t, rr, "you are not allowed to change this upload")

	upload.IsAdmin = true
	ctx.GetConfig().FeatureShortLink = common.FeatureDisabled
	rr = ctx.NewRecorder(req)
	CreateShortLink(ctx, rr, req)
	context.TestBadRequest(t, rr, "short links are disabled")
}
