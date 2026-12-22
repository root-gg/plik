package middleware

import (
	"net/http"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// BlockBotDownload blocks messaging app link preview bots from downloading
// one-shot and streaming files. These bots generate link previews which
// would consume the single download opportunity or the stream data,
// preventing the real recipient from accessing the file.
func BlockBotDownload(ctx *context.Context, next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		// Only block GET requests (HEAD is harmless for one-shot/stream)
		if req.Method != "GET" {
			next.ServeHTTP(resp, req)
			return
		}

		upload := ctx.GetUpload()
		if upload == nil {
			// Let the handler panic with the appropriate message
			next.ServeHTTP(resp, req)
			return
		}

		if (upload.OneShot || upload.Stream) && common.IsLinkPreviewBot(req) {
			ctx.NotAcceptable("Messaging app link preview bots are not allowed to download one-shot or streaming files")
			return
		}

		next.ServeHTTP(resp, req)
	})
}
