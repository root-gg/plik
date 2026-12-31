package middleware

import (
	"net/http"

	"github.com/gorilla/mux"

	"github.com/root-gg/plik/server/context"
)

// SelfOrAdmin middleware for the /user/{userID} routes, to allow only this user and the administrators.
// The next handlers work on this user, that ctx.GetUser() returns.
func SelfOrAdmin(ctx *context.Context, next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		userID := mux.Vars(req)["userID"]
		if userID != ctx.GetUser().ID {
			if !ctx.IsAdmin() {
				ctx.Forbidden("you need administrator privileges")
				return
			}

			user, err := ctx.GetMetadataBackend().GetUser(userID)
			if err != nil {
				ctx.InternalServerError("unable to get user", err)
				return
			}
			if user == nil {
				ctx.NotFound("user not found")
				return
			}

			ctx.SaveOriginalUser()
			ctx.SetUser(user)
		}

		next.ServeHTTP(resp, req)
	})
}
