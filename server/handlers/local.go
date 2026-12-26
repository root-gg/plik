package handlers

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// LoginParams to be POSTed by clients to authenticate
type LoginParams struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// LocalLogin handler to authenticate local users
func LocalLogin(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	config := ctx.GetConfig()

	if config.FeatureAuthentication == common.FeatureDisabled {
		ctx.BadRequest("authentication is disabled")
		return
	}

	if !config.LocalAuthentication {
		ctx.BadRequest("local authentication is disabled")
		return
	}

	// The page of an attacker could log its visitors in to the account of the attacker
	if req.Header.Get("Sec-Fetch-Site") == "cross-site" {
		ctx.Forbidden("login refused, it comes from another site")
		return
	}

	// Read request body
	defer func() { _ = req.Body.Close() }()
	body, err := io.ReadAll(req.Body)
	if err != nil {
		ctx.BadRequest("unable to read request body : %s", err)
		return
	}

	loginParams := &LoginParams{}
	err = json.Unmarshal(body, loginParams)
	if err != nil {
		ctx.BadRequest("unable to deserialize request body : %s", err)
		return
	}

	if loginParams.Login == "" {
		ctx.MissingParameter("login")
		return
	}

	if loginParams.Password == "" {
		ctx.MissingParameter("password")
		return
	}

	// Get user from metadata backend
	user, err := ctx.GetMetadataBackend().GetUser(common.GetUserID(common.ProviderLocal, loginParams.Login))
	if err != nil {
		ctx.InternalServerError("unable to get user from metadata backend", err)
		return
	}

	if user == nil {
		ctx.Forbidden("invalid credentials")
		return
	}

	if !common.CheckPasswordHash(loginParams.Password, user.Password) {
		ctx.Forbidden("invalid credentials")
		return
	}

	// Set Plik session cookie and xsrf cookie
	sessionCookie, xsrfCookie, err := ctx.GetAuthenticator().GenAuthCookies(user)
	if err != nil {
		ctx.InternalServerError("unable to generate session cookies", err)
		return
	}
	http.SetCookie(resp, sessionCookie)
	http.SetCookie(resp, xsrfCookie)

	_, _ = resp.Write([]byte("ok"))
}
