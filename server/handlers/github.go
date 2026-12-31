package handlers

import (
	"net/http"
	"slices"
	"strconv"

	"golang.org/x/oauth2"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

var githubEndpoint = oauth2.Endpoint{
	AuthURL:  "https://github.com/login/oauth/authorize",
	TokenURL: "https://github.com/login/oauth/access_token",
}
var githubProfileURL = "https://api.github.com/user"
var githubOrgsURL = "https://api.github.com/user/orgs"

type githubOrg struct {
	Login string `json:"login"`
}

func githubOAuthConfig(config *common.Configuration) *oauth2.Config {
	scopes := []string{"read:user", "user:email"}
	if len(config.GitHubValidOrganizations) > 0 {
		scopes = append(scopes, "read:org")
	}

	return &oauth2.Config{
		ClientID:     config.GitHubAPIClientID,
		ClientSecret: config.GitHubAPISecret,
		Endpoint:     githubEndpoint,
		Scopes:       scopes,
	}
}

// GitHubLogin return GitHub OAuth2 user consent URL.
func GitHubLogin(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	config := ctx.GetConfig()
	if !config.GitHubAuthentication {
		ctx.BadRequest("GitHub authentication is disabled")
		return
	}

	startOAuthLogin(ctx, resp, githubOAuthConfig(config), "/auth/github/callback")
}

// GitHubCallback authenticate GitHub user.
func GitHubCallback(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	config := ctx.GetConfig()
	if !config.GitHubAuthentication {
		ctx.BadRequest("GitHub authentication is disabled")
		return
	}

	token := finishOAuthLogin(ctx, resp, req, githubOAuthConfig(config))
	if token == nil {
		return
	}

	var profile struct {
		ID        int64  `json:"id"`
		Login     string `json:"login"`
		Name      string `json:"name"`
		Email     string `json:"email"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := callProviderWithToken(req, githubProfileURL, token, &profile); err != nil {
		ctx.InternalServerError("unable to get user info from GitHub", err)
		return
	}

	// Checked at every login: a user who leaves the organizations can't log in anymore
	if len(config.GitHubValidOrganizations) > 0 {
		var orgs []githubOrg
		// GitHub only returns 30 organizations by default, 100 is the maximum
		if err := callProviderWithToken(req, githubOrgsURL+"?per_page=100", token, &orgs); err != nil {
			ctx.InternalServerError("unable to get organizations from GitHub", err)
			return
		}
		if !slices.ContainsFunc(orgs, func(org githubOrg) bool { return containsFold(config.GitHubValidOrganizations, org.Login) }) {
			ctx.Forbidden("unauthorized organization")
			return
		}
	}

	user := common.NewUser(common.ProviderGitHub, profile.Login)
	user.ProviderUserID = strconv.FormatInt(profile.ID, 10)
	user.Login = profile.Login
	user.Name = profile.Name
	user.Email = profile.Email
	user.ProfilePicture = profile.AvatarURL
	loginUser(ctx, resp, req, user)
}
