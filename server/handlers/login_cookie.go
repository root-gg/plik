package handlers

import (
	"net/http"

	"github.com/root-gg/plik/server/context"
)

// loginCookieName is the cookie that remembers which login a browser started
const loginCookieName = "plik-login"

// setLoginCookie saves the state of a Google, GitHub or OIDC login in the browser that starts it
func setLoginCookie(ctx *context.Context, resp http.ResponseWriter, state string) {
	config := ctx.GetConfig()
	http.SetCookie(resp, &http.Cookie{
		Name:     loginCookieName,
		Value:    state,
		Path:     config.GetPath(),
		MaxAge:   300, // 5 minutes, like the state
		Secure:   config.AssumeHTTPS,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// checkLoginCookie refuses a login started in another browser.
// The callback link of an attacker would log the victim in to the account of the attacker.
func checkLoginCookie(ctx *context.Context, state string) bool {
	cookie, err := ctx.GetReq().Cookie(loginCookieName)
	if err != nil || cookie.Value != state {
		ctx.Forbidden("this login wasn't started in this browser, please try again")
		return false
	}

	return true
}
