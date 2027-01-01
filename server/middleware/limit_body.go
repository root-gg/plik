package middleware

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	"github.com/root-gg/plik/server/context"
)

// maxAPIBodySize is the maximum allowed request body size for API endpoints (1 MiB).
// File upload endpoints have their own stream-based size limiting in the preprocessor.
const maxAPIBodySize = 1 << 20

// LimitBody reads the small JSON body of the API endpoints, and refuses the oversized ones.
//
// It reads it before the rights are checked. Otherwise, an administrator could open a request, wait
// until they lose their rights, then send the body.
//
// It skips requests that don't carry a body (GET, HEAD, DELETE, OPTIONS)
// and file uploads (PUT and some paths) which have their own stream-based size limiting.
func LimitBody(ctx *context.Context, next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		// Only limit methods that carry a JSON body
		if req.Method != http.MethodPost && req.Method != http.MethodPatch {
			next.ServeHTTP(resp, req)
			return
		}

		// Skip file upload paths (they have stream-based size limiting)
		if req.URL.Path == "/" ||
			strings.HasPrefix(req.URL.Path, "/file/") ||
			strings.HasPrefix(req.URL.Path, "/stream/") {
			next.ServeHTTP(resp, req)
			return
		}

		body, err := io.ReadAll(http.MaxBytesReader(resp, req.Body, maxAPIBodySize))
		if err != nil {
			ctx.BadRequest("unable to read request body : %s", err)
			return
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(resp, req)
	})
}
