package handlers

import (
	goContext "context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// The steps shared by the logins. With Google, GitHub and OIDC:
//   - startOAuthLogin sends the user to the provider
//   - finishOAuthLogin gets an access token when the user comes back
//   - callProviderWithToken reads the profile of the user with this token
//   - loginUser creates or updates the user, and opens the session
//
// OVH has its own API instead of OAuth2, and shares the cookie and loginUser.

// loginCookieName is the cookie that remembers a login while the user is at the provider
const loginCookieName = "plik-login"

// loginTimeout is how many seconds the user has to come back from the provider
const loginTimeout = 300

// maxProviderResponseSize is the maximum size of an answer of a login provider (1MB)
const maxProviderResponseSize = 1 << 20

// providerHTTPClient calls the login providers
var providerHTTPClient = &http.Client{Timeout: 10 * time.Second}

// setLoginCookie remembers a login in the browser that starts it. A negative maxAge deletes the cookie.
func setLoginCookie(ctx *context.Context, resp http.ResponseWriter, login url.Values, maxAge int) {
	http.SetCookie(resp, ctx.GetAuthenticator().NewCookie(loginCookieName, login.Encode(), maxAge))
}

// getLoginCookie returns the login started in this browser, empty if there is none
func getLoginCookie(req *http.Request) url.Values {
	cookie, err := req.Cookie(loginCookieName)
	if err != nil {
		return nil
	}
	login, _ := url.ParseQuery(cookie.Value)
	return login
}

// redirectToLogin opens the login page for a user who comes back without the cookie of this login:
//   - the login took more than 5 minutes
//   - it was started at another address than PlikDomain. The next one works, the login page is now at PlikDomain
//   - the link comes from an attacker, and would log the user in to the account of the attacker
func redirectToLogin(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	ctx.GetLogger().Info("login refused : it has expired, or was started in another browser or at another address")
	http.Redirect(resp, req, ctx.GetConfig().Path+"/#/login", http.StatusFound)
}

// startOAuthLogin answers with the consent URL of the provider, and remembers the login in this browser
func startOAuthLogin(ctx *context.Context, resp http.ResponseWriter, conf *oauth2.Config, callbackPath string) {
	redirectURL, err := getRedirectURL(ctx, callbackPath)
	if err != nil {
		ctx.Error(err)
		return
	}
	conf.RedirectURL = redirectURL

	state := common.GenerateRandomID(32)
	verifier := oauth2.GenerateVerifier()
	setLoginCookie(ctx, resp, url.Values{
		"state":       {state},
		"verifier":    {verifier},
		"redirectURL": {redirectURL},
	}, loginTimeout)

	_, _ = resp.Write([]byte(conf.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))))
}

// finishOAuthLogin returns the access token of a user who comes back from the provider, nil if the login is refused
func finishOAuthLogin(ctx *context.Context, resp http.ResponseWriter, req *http.Request, conf *oauth2.Config) *oauth2.Token {
	login := getLoginCookie(req)
	state := req.URL.Query().Get("state")
	if state == "" || state != login.Get("state") {
		redirectToLogin(ctx, resp, req)
		return nil
	}

	code := req.URL.Query().Get("code")
	if code == "" {
		// The reason is for example access_denied, when the user cancels
		ctx.Forbidden("login canceled or refused by the provider : %s", req.URL.Query().Get("error"))
		return nil
	}

	conf.RedirectURL = login.Get("redirectURL")
	clientCtx := goContext.WithValue(req.Context(), oauth2.HTTPClient, providerHTTPClient)
	token, err := conf.Exchange(clientCtx, code, oauth2.VerifierOption(login.Get("verifier")))
	if err != nil {
		ctx.InternalServerError("unable to get an access token from the login provider", err)
		return nil
	}

	return token
}

// callProvider sends a request to a login provider and decodes its answer
func callProvider(req *http.Request, answer any) error {
	resp, err := providerHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProviderResponseSize))
	if err != nil {
		return err
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return common.NewHTTPError(fmt.Sprintf("%s returned status %d : %s", req.URL, resp.StatusCode, body), nil, resp.StatusCode)
	}
	return json.Unmarshal(body, answer)
}

// callProviderWithToken reads what the user gave access to, e.g. https://api.github.com/user
func callProviderWithToken(req *http.Request, url string, token *oauth2.Token, answer any) error {
	providerReq, err := http.NewRequestWithContext(req.Context(), http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	providerReq.Header.Set("Authorization", "Bearer "+token.AccessToken)
	return callProvider(providerReq, answer)
}

// containsFold returns true if the list has this value in upper or lower case, e.g. Example.com
func containsFold(list []string, value string) bool {
	return slices.ContainsFunc(list, func(item string) bool { return strings.EqualFold(item, value) })
}

// checkEmailDomain refuses the users who are not from one of the valid domains, an empty list accepts everyone.
// It runs at every login: removing a domain from the list also locks out its existing users.
func checkEmailDomain(ctx *context.Context, email string, validDomains []string) bool {
	if len(validDomains) == 0 {
		return true
	}

	_, domain, found := strings.Cut(email, "@")
	if !found || !containsFold(validDomains, domain) {
		ctx.Forbidden("unauthorized domain name")
		return false
	}
	return true
}

// loginUser logs in the user described by the provider.
// Their account is created at the first login, and updated at the next ones.
func loginUser(ctx *context.Context, resp http.ResponseWriter, req *http.Request, profile *common.User) {
	if profile.ID == common.GetUserID(profile.Provider, "") {
		ctx.InternalServerError("the login provider didn't say who the user is", nil)
		return
	}

	user, err := ctx.GetMetadataBackend().GetUserFromProvider(profile)
	if err != nil {
		ctx.InternalServerError("unable to get user from metadata backend", err)
		return
	}

	if user == nil {
		if !ctx.IsWhitelisted() {
			ctx.Forbidden("unable to create user from untrusted source IP address")
			return
		}

		user = profile
		err = ctx.GetMetadataBackend().CreateUser(user)
		if err != nil {
			ctx.InternalServerError("unable to create user", err)
			return
		}
	} else {
		if !user.AcceptsProviderUserID(profile.ProviderUserID) {
			ctx.Forbidden("this username or address belongs to another user, please contact your administrator")
			return
		}

		err = ctx.GetMetadataBackend().UpdateUserFromProvider(user, profile)
		if err != nil {
			ctx.InternalServerError("unable to update user", err)
			return
		}
	}

	if !setSessionCookies(ctx, resp, user) {
		return
	}
	setLoginCookie(ctx, resp, nil, -1)

	http.Redirect(resp, req, ctx.GetConfig().Path+"/#/login", http.StatusFound)
}

// setSessionCookies opens a session for the user in this browser
func setSessionCookies(ctx *context.Context, resp http.ResponseWriter, user *common.User) bool {
	sessionCookie, xsrfCookie, err := ctx.GetAuthenticator().GenAuthCookies(user)
	if err != nil {
		ctx.InternalServerError("unable to generate session cookies", err)
		return false
	}

	http.SetCookie(resp, sessionCookie)
	http.SetCookie(resp, xsrfCookie)
	return true
}
