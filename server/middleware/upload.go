package middleware

import (
	"crypto/subtle"
	"fmt"
	"net/http"

	"github.com/gorilla/mux"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// Upload retrieve the requested upload metadata from the metadataBackend and save it to the request context.
func Upload(ctx *context.Context, next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		log := ctx.GetLogger()

		// Get the upload id from the url params
		vars := mux.Vars(req)
		uploadID := vars["uploadID"]
		if uploadID == "" {
			ctx.MissingParameter("upload id")
			return
		}

		// Get upload metadata
		upload, err := ctx.GetMetadataBackend().GetUpload(uploadID)
		if err != nil {
			ctx.InternalServerError("unable to get upload metadata", err)
			return
		}
		if upload == nil {
			ctx.NotFound("upload %s not found", uploadID)
			return
		}

		// Update request logger prefix
		prefix := fmt.Sprintf("%s[%s]", log.Prefix, uploadID)
		log.SetPrefix(prefix)

		// Test if upload is not expired
		if upload.IsExpired() {
			ctx.NotFound("upload %s has expired", uploadID)
			return
		}

		// Save upload in the request context
		ctx.SetUpload(upload)

		// Being admin of an upload means that you can :
		//  - Add files to the upload
		//  - Remove the upload
		// There are several ways to be considered admin of an upload
		//  - Providing the correct UploadToken (authenticated or not)
		//  - Being authenticated with an Admin user
		//  - Being authenticated with a cookie with the user having created the upload
		//  - Being authenticated with a token with the user and token having create the upload

		upload.IsAdmin = false
		uploadToken := req.Header.Get("X-UploadToken")
		if uploadToken != "" && subtle.ConstantTimeCompare([]byte(uploadToken), []byte(upload.UploadToken)) == 1 {
			upload.IsAdmin = true
		} else {
			token := ctx.GetToken()
			if token != nil {
				// A user authenticated with a token can manage uploads created with such token
				if subtle.ConstantTimeCompare([]byte(upload.Token), []byte(token.Token)) == 1 {
					upload.IsAdmin = true
				}
			} else {
				// Check if upload belongs to user or if user is admin
				if ctx.IsAdmin() {
					upload.IsAdmin = true
				} else {
					user := ctx.GetUser()
					if user != nil && upload.User == ctx.GetUser().ID {
						upload.IsAdmin = true
					}
				}
			}
		}

		forbidden := func(message string) {
			if browserChallenge(ctx, resp, req, upload) {
				return
			}
			resp.Header().Set("WWW-Authenticate", "Basic realm=\"plik\"")

			message = fmt.Sprintf("please provide valid credentials to access this upload : %s", message)

			// Shouldn't redirect here to let the browser ask for credentials and retry
			ctx.SetRedirectOnFailure(false)
			ctx.Fail(message, nil, http.StatusUnauthorized)
		}

		if upload.ProtectedByPassword {
			// Or a CDN could serve the files without the password
			resp.Header().Set("Cache-Control", "private")
		}

		// Handle basic auth if upload is password protected
		if upload.ProtectedByPassword && !upload.IsAdmin && !isUnlocked(ctx, req, upload) {
			// The password is enough: any login is accepted, as recipients rarely know it
			_, password, ok := req.BasicAuth()
			if !ok {
				forbidden("missing or invalid Authorization header")
				return
			}
			if !common.CheckUploadPassword(upload, password) {
				forbidden("invalid credentials")
				return
			}
		}

		// Extend upload expiration date by TTL each time an upload is directly accessed
		if upload.ExtendTTL {
			upload.ExtendExpirationDate()
			err := ctx.GetMetadataBackend().UpdateUploadExpirationDate(upload)
			if err != nil {
				ctx.InternalServerError("unable to extend upload expiration date", err)
				return
			}
		}

		next.ServeHTTP(resp, req)
	})
}
