package middleware

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

func TestBlockBotDownload(t *testing.T) {
	for _, test := range []struct {
		name      string
		upload    *common.Upload
		method    string
		userAgent string
		blocked   bool
	}{
		{"one shot", &common.Upload{OneShot: true}, "GET", "Slackbot-LinkExpanding 1.0", true},
		{"stream", &common.Upload{Stream: true}, "GET", "WhatsApp/2.23.20.0", true},
		{"normal upload", &common.Upload{}, "GET", "Slackbot-LinkExpanding 1.0", false},
		{"not a bot", &common.Upload{OneShot: true}, "GET", "curl/7.68.0", false},
		{"HEAD", &common.Upload{OneShot: true}, "HEAD", "Slackbot-LinkExpanding 1.0", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := newTestingContext(common.NewConfiguration())
			test.upload.InitializeForTests()
			ctx.SetUpload(test.upload)

			req, err := http.NewRequest(test.method, "/file/test", nil)
			require.NoError(t, err)
			req.Header.Set("User-Agent", test.userAgent)

			rr := ctx.NewRecorder(req)
			BlockBotDownload(ctx, common.DummyHandler).ServeHTTP(rr, req)
			if test.blocked {
				context.TestFail(t, rr, http.StatusNotAcceptable, "link preview bots are not allowed")
			} else {
				context.TestOK(t, rr)
			}
		})
	}
}
