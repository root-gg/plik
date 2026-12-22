package middleware

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

func TestBlockBotDownloadOneShotBlocked(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	upload := &common.Upload{OneShot: true}
	upload.InitializeForTests()
	ctx.SetUpload(upload)

	req, err := http.NewRequest("GET", "/file/test", &bytes.Buffer{})
	require.NoError(t, err)
	req.Header.Set("User-Agent", "Slackbot-LinkExpanding 1.0")

	rr := ctx.NewRecorder(req)
	BlockBotDownload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	context.TestFail(t, rr, http.StatusNotAcceptable, "link preview bots are not allowed")
}

func TestBlockBotDownloadStreamingBlocked(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	upload := &common.Upload{Stream: true}
	upload.InitializeForTests()
	ctx.SetUpload(upload)

	req, err := http.NewRequest("GET", "/file/test", &bytes.Buffer{})
	require.NoError(t, err)
	req.Header.Set("User-Agent", "WhatsApp/2.23.20.0")

	rr := ctx.NewRecorder(req)
	BlockBotDownload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	context.TestFail(t, rr, http.StatusNotAcceptable, "link preview bots are not allowed")
}

func TestBlockBotDownloadNormalUploadAllowed(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	upload := &common.Upload{}
	upload.InitializeForTests()
	ctx.SetUpload(upload)

	req, err := http.NewRequest("GET", "/file/test", &bytes.Buffer{})
	require.NoError(t, err)
	req.Header.Set("User-Agent", "Slackbot-LinkExpanding 1.0")

	rr := ctx.NewRecorder(req)
	BlockBotDownload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	context.TestOK(t, rr)
}

func TestBlockBotDownloadNormalUserAgentOneShotAllowed(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	upload := &common.Upload{OneShot: true}
	upload.InitializeForTests()
	ctx.SetUpload(upload)

	req, err := http.NewRequest("GET", "/file/test", &bytes.Buffer{})
	require.NoError(t, err)
	req.Header.Set("User-Agent", "curl/7.68.0")

	rr := ctx.NewRecorder(req)
	BlockBotDownload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	context.TestOK(t, rr)
}

func TestBlockBotDownloadHEADAllowed(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	upload := &common.Upload{OneShot: true}
	upload.InitializeForTests()
	ctx.SetUpload(upload)

	req, err := http.NewRequest("HEAD", "/file/test", &bytes.Buffer{})
	require.NoError(t, err)
	req.Header.Set("User-Agent", "Slackbot-LinkExpanding 1.0")

	rr := ctx.NewRecorder(req)
	BlockBotDownload(ctx, common.DummyHandler).ServeHTTP(rr, req)

	context.TestOK(t, rr)
}
