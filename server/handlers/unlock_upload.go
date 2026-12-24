package handlers

import (
	"net/http"

	"github.com/root-gg/plik/server/context"
)

// UnlockUpload sets the cookie that gives the browser the same access as the password
func UnlockUpload(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	cookie, err := ctx.GetAuthenticator().GenUnlockCookie(ctx.GetUpload())
	if err != nil {
		ctx.InternalServerError("unable to generate unlock cookie", err)
		return
	}
	http.SetCookie(resp, cookie)

	_, _ = resp.Write([]byte("ok"))
}
