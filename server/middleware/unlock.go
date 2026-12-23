package middleware

import (
	"encoding/json"
	"net/http"

	"github.com/root-gg/plik/server/context"
)

// UnlockPassword moves the password from the request body to the Authorization header, where Upload checks it.
// The web app can't send that header itself: a proxy in front of Plik may need it for its own login.
func UnlockPassword(ctx *context.Context, next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		// Getting a new cookie takes the password or the upload token
		req.Header.Del("Cookie")

		if req.Header.Get("X-UploadToken") == "" {
			var params struct{ Password string }
			err := json.NewDecoder(req.Body).Decode(&params)
			if err != nil {
				ctx.BadRequest("unable to deserialize request body : %s", err)
				return
			}
			req.SetBasicAuth("", params.Password)
		}

		next.ServeHTTP(resp, req)
	})
}
