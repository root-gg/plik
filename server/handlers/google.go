package handlers

import (
	"net/http"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

var googleEndpoint = google.Endpoint
var googleProfileURL = "https://www.googleapis.com/oauth2/v2/userinfo"

func googleOAuthConfig(config *common.Configuration) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     config.GoogleAPIClientID,
		ClientSecret: config.GoogleAPISecret,
		Endpoint:     googleEndpoint,
		Scopes: []string{
			"https://www.googleapis.com/auth/userinfo.email",
			"https://www.googleapis.com/auth/userinfo.profile",
		},
	}
}

// GoogleLogin return google api user consent URL.
func GoogleLogin(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	config := ctx.GetConfig()
	if !config.GoogleAuthentication {
		ctx.BadRequest("Google authentication is disabled")
		return
	}

	startOAuthLogin(ctx, resp, googleOAuthConfig(config), "/auth/google/callback")
}

// GoogleCallback authenticate google user.
func GoogleCallback(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	config := ctx.GetConfig()
	if !config.GoogleAuthentication {
		ctx.BadRequest("Google authentication is disabled")
		return
	}

	token := finishOAuthLogin(ctx, resp, req, googleOAuthConfig(config))
	if token == nil {
		return
	}

	var profile struct {
		ID      string `json:"id"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	if err := callProviderWithToken(req, googleProfileURL, token, &profile); err != nil {
		ctx.InternalServerError("unable to get user info from Google", err)
		return
	}

	if !checkEmailDomain(ctx, profile.Email, config.GoogleValidDomains) {
		return
	}

	user := common.NewUser(common.ProviderGoogle, profile.Email)
	user.ProviderUserID = profile.ID
	user.Login = profile.Email
	user.Name = profile.Name
	user.Email = profile.Email
	user.ProfilePicture = profile.Picture
	loginUser(ctx, resp, req, user)
}
