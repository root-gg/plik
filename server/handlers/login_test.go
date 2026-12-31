package handlers

import (
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
	"github.com/root-gg/plik/server/metadata"
)

// fakeProvider answers like Google, GitHub, OIDC and OVH
type fakeProvider struct {
	profile map[string]any // what it says about the user
	idToken jwt.MapClaims  // OIDC only
	orgs    []githubOrg    // GitHub only
	down    bool           // it only answers with errors
	url     string

	consent  url.Values // parameters of the OAuth2 consent URL
	callback string     // address where the provider sends the user back
	canceled bool       // the user refused, OVH only
}

func (provider *fakeProvider) ServeHTTP(resp http.ResponseWriter, req *http.Request) {
	if provider.down {
		http.Error(resp, "down", http.StatusInternalServerError)
		return
	}

	var answer any
	switch req.URL.Path {
	case "/.well-known/openid-configuration":
		answer = map[string]string{
			"authorization_endpoint": provider.url + "/authorize",
			"token_endpoint":         provider.url + "/token",
			"userinfo_endpoint":      provider.url + "/profile",
		}
	case "/token":
		// Only the server that started the login knows the PKCE verifier
		if req.FormValue("code") != "code" ||
			req.FormValue("redirect_uri") != provider.consent.Get("redirect_uri") ||
			oauth2.S256ChallengeFromVerifier(req.FormValue("code_verifier")) != provider.consent.Get("code_challenge") {
			http.Error(resp, "invalid_grant", http.StatusBadRequest)
			return
		}
		token := map[string]any{"access_token": "token", "token_type": "Bearer"}
		if provider.idToken != nil {
			token["id_token"], _ = jwt.NewWithClaims(jwt.SigningMethodHS256, provider.idToken).SignedString([]byte("key"))
		}
		answer = token
	case "/profile", "/orgs":
		if req.Header.Get("Authorization") != "Bearer token" {
			http.Error(resp, "invalid token", http.StatusUnauthorized)
			return
		}
		answer = provider.profile
		if req.URL.Path == "/orgs" {
			orgs := provider.orgs
			if req.FormValue("per_page") != "100" && len(orgs) > 30 {
				orgs = orgs[:30] // like GitHub
			}
			answer = orgs
		}
	case "/auth/credential":
		var login struct{ Redirection string }
		_ = json.NewDecoder(req.Body).Decode(&login)
		provider.callback = login.Redirection
		answer = ovhUserConsentResponse{ValidationURL: provider.url + "/validation", ConsumerKey: "consumerKey"}
	case "/me":
		signed := "secret+consumerKey+GET+" + provider.url + "/me++" + req.Header.Get("X-Ovh-Timestamp")
		if provider.canceled || req.Header.Get("X-Ovh-Application") != "id" ||
			req.Header.Get("X-Ovh-Consumer") != "consumerKey" ||
			req.Header.Get("X-Ovh-Signature") != fmt.Sprintf("$1$%x", sha1.Sum([]byte(signed))) {
			http.Error(resp, "invalid signature", http.StatusForbidden)
			return
		}
		answer = provider.profile
	}
	resp.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(resp).Encode(answer)
}

// newLoginContext returns a context with every login method enabled, and the provider they all use
func newLoginContext(t *testing.T) (*context.Context, *fakeProvider) {
	provider := &fakeProvider{}
	server := httptest.NewServer(provider)
	t.Cleanup(server.Close)
	provider.url = server.URL

	config := common.NewConfiguration()
	config.FeatureAuthentication = common.FeatureEnabled
	config.GoogleAuthentication, config.GoogleAPIClientID, config.GoogleAPISecret = true, "id", "secret"
	config.GitHubAuthentication, config.GitHubAPIClientID, config.GitHubAPISecret = true, "id", "secret"
	config.OIDCAuthentication, config.OIDCClientID, config.OIDCClientSecret = true, "id", "secret"
	config.OvhAuthentication, config.OvhAPIKey, config.OvhAPISecret = true, "id", "secret"
	config.OvhAPIEndpoint = server.URL
	config.OIDCProviderURL = server.URL
	config.Path = "/plik"

	googleEndpoint = oauth2.Endpoint{AuthURL: server.URL + "/authorize", TokenURL: server.URL + "/token"}
	googleProfileURL = server.URL + "/profile"
	githubEndpoint = googleEndpoint
	githubProfileURL = server.URL + "/profile"
	githubOrgsURL = server.URL + "/orgs"
	require.NoError(t, InitOIDCDiscovery(server.URL))

	ctx := newTestingContext(config)
	ctx.SetAuthenticator(&common.SessionAuthenticator{SignatureKey: "sigkey", SessionTimeout: 60, Path: config.GetPath()})
	return ctx, provider
}

type loginHandler func(ctx *context.Context, resp http.ResponseWriter, req *http.Request)

type loginMethod struct {
	name            string
	login, callback loginHandler
	profile         map[string]any // answer of the provider
	user            common.User    // user created from this answer
}

var googleMethod = loginMethod{
	"google", GoogleLogin, GoogleCallback,
	map[string]any{"id": "1234", "email": "jane@example.com", "name": "Jane Doe", "picture": "https://example.com/jane.jpg"},
	common.User{ID: "google:jane@example.com", ProviderUserID: "1234", Login: "jane@example.com", ProfilePicture: "https://example.com/jane.jpg"},
}

var githubMethod = loginMethod{
	"github", GitHubLogin, GitHubCallback,
	map[string]any{"id": 1234, "login": "jane", "email": "jane@example.com", "name": "Jane Doe", "avatar_url": "https://example.com/jane.jpg"},
	common.User{ID: "github:jane", ProviderUserID: "1234", Login: "jane", ProfilePicture: "https://example.com/jane.jpg"},
}

var oidcMethod = loginMethod{
	"oidc", OIDCLogin, OIDCCallback,
	map[string]any{"sub": "1234", "preferred_username": "jane", "email": "jane@example.com", "name": "Jane Doe", "picture": "https://example.com/jane.jpg"},
	common.User{ID: "oidc:1234", Login: "jane", ProfilePicture: "https://example.com/jane.jpg"},
}

var ovhMethod = loginMethod{
	"ovh", OvhLogin, OvhCallback,
	map[string]any{"nichandle": "jd1234-ovh", "email": "jane@example.com", "firstname": "Jane", "name": "Doe"},
	common.User{ID: "ovh:jd1234-ovh", Login: "jd1234-ovh"},
}

var loginMethods = []loginMethod{googleMethod, githubMethod, oidcMethod, ovhMethod}

// start sends a user to the provider, and returns the callback request the provider sends them back with
func (method loginMethod) start(t *testing.T, ctx *context.Context, provider *fakeProvider) *http.Request {
	req := httptest.NewRequest("GET", "/auth/"+method.name+"/login", nil)
	req.Header.Set("Referer", "https://plik.example.com/")
	rr := ctx.NewRecorder(req)
	method.login(ctx, rr, req)
	context.TestOK(t, rr)

	consentURL, err := url.Parse(rr.Body.String())
	require.NoError(t, err)
	provider.consent = consentURL.Query()
	if method.name != "ovh" {
		provider.callback = provider.consent.Get("redirect_uri")
	}
	// Admins have this address in the settings of the provider
	require.Equal(t, "https://plik.example.com/plik/auth/"+method.name+"/callback", provider.callback)

	callback := httptest.NewRequest("GET", "/auth/"+method.name+"/callback?code=code&state="+provider.consent.Get("state"), nil)
	for _, cookie := range rr.Result().Cookies() {
		callback.AddCookie(cookie)
	}
	return callback
}

// finish calls the callback of the login
func (method loginMethod) finish(ctx *context.Context, callback *http.Request) *httptest.ResponseRecorder {
	rr := ctx.NewRecorder(callback)
	method.callback(ctx, rr, callback)
	return rr
}

// run does a whole login with this answer of the provider
func (method loginMethod) run(t *testing.T, ctx *context.Context, provider *fakeProvider, profile map[string]any) *httptest.ResponseRecorder {
	provider.profile = profile
	return method.finish(ctx, method.start(t, ctx, provider))
}

// requireLoggedIn checks that the browser has a session for the user, and returns the user
func requireLoggedIn(t *testing.T, ctx *context.Context, rr *httptest.ResponseRecorder, userID string) *common.User {
	require.Equal(t, http.StatusFound, rr.Code, rr.Body.String())
	require.Equal(t, "/plik/#/login", rr.Header().Get("Location"))

	cookies := map[string]*http.Cookie{}
	for _, cookie := range rr.Result().Cookies() {
		cookies[cookie.Name] = cookie
	}
	require.Contains(t, cookies, common.SessionCookieName)
	require.Contains(t, cookies, common.XSRFCookieName)
	require.Negative(t, cookies[loginCookieName].MaxAge, "the login cookie is not deleted")

	user, err := ctx.GetMetadataBackend().GetUser(userID)
	require.NoError(t, err)
	require.NotNil(t, user, "missing user")

	session, err := ctx.GetAuthenticator().ParseSessionCookie(cookies[common.SessionCookieName].Value)
	require.NoError(t, err)
	require.Equal(t, userID, session.UserID)
	require.Equal(t, user.SessionDigest(), session.Digest, "the session is not valid")
	return user
}

func TestLogin(t *testing.T) {
	for _, method := range loginMethods {
		t.Run(method.name, func(t *testing.T) {
			ctx, provider := newLoginContext(t)

			user := requireLoggedIn(t, ctx, method.run(t, ctx, provider, method.profile), method.user.ID)
			require.Equal(t, method.name, user.Provider)
			require.Equal(t, method.user.ProviderUserID, user.ProviderUserID)
			require.Equal(t, method.user.Login, user.Login)
			require.Equal(t, "Jane Doe", user.Name)
			require.Equal(t, "jane@example.com", user.Email)
			require.Equal(t, method.user.ProfilePicture, user.ProfilePicture)
		})
	}
}

// The next logins only update what the provider says about the user
func TestLoginExistingUser(t *testing.T) {
	for _, method := range loginMethods {
		t.Run(method.name, func(t *testing.T) {
			ctx, provider := newLoginContext(t)
			ctx.GetConfig().UploadWhitelist = []string{"1.1.1.1"}
			require.NoError(t, ctx.GetConfig().Initialize())

			// This user didn't log in since Plik 1.5, which added the provider user ID
			user := &common.User{ID: method.user.ID, Provider: method.name, Login: method.user.Login, Name: "Old Name", ProfilePicture: "old.jpg", IsAdmin: true, MaxTTL: 42}
			require.NoError(t, ctx.GetMetadataBackend().CreateUser(user))

			profile := maps.Clone(method.profile)
			delete(profile, "picture")
			delete(profile, "avatar_url")
			user = requireLoggedIn(t, ctx, method.run(t, ctx, provider, profile), method.user.ID)
			require.Equal(t, "Jane Doe", user.Name)
			require.Equal(t, "jane@example.com", user.Email)
			require.Equal(t, method.user.ProviderUserID, user.ProviderUserID)
			require.Equal(t, "old.jpg", user.ProfilePicture, "a missing field erased the previous value")
			require.True(t, user.IsAdmin)
			require.Equal(t, 42, user.MaxTTL)
		})
	}
}

func TestLoginRefused(t *testing.T) {
	for _, method := range loginMethods {
		t.Run(method.name, func(t *testing.T) {
			ctx, provider := newLoginContext(t)

			// The provider answers without a user ID
			context.TestInternalServerError(t, method.run(t, ctx, provider, map[string]any{"name": "Doe"}), "who the user is")

			// The provider is down
			callback := method.start(t, ctx, provider)
			provider.down = true
			context.TestInternalServerError(t, method.finish(ctx, callback), "")
			provider.down = false

			// New users only come from the whitelist
			ctx.GetConfig().UploadWhitelist = []string{"1.1.1.1"}
			require.NoError(t, ctx.GetConfig().Initialize())
			context.TestForbidden(t, method.run(t, ctx, provider, method.profile), "unable to create user from untrusted source IP address")

			count, err := ctx.GetMetadataBackend().CountUsers(metadata.UserFilters{})
			require.NoError(t, err)
			require.Zero(t, count)

			// The login method is not configured
			ctx.SetConfig(common.NewConfiguration())
			for _, handler := range []loginHandler{method.login, method.callback} {
				req := httptest.NewRequest("GET", "/", nil)
				rr := ctx.NewRecorder(req)
				handler(ctx, rr, req)
				context.TestBadRequest(t, rr, "authentication is disabled")
			}
		})
	}
}

// requireLoginPage checks that the user goes back to the login page, without a session
func requireLoginPage(t *testing.T, resp *httptest.ResponseRecorder) {
	require.Equal(t, http.StatusFound, resp.Code)
	require.Equal(t, "/plik/#/login", resp.Header().Get("Location"))
	require.Empty(t, resp.Result().Cookies())
}

// The callback link of an attacker would log the victim in to the account of the attacker
func TestLoginStartedInAnotherBrowser(t *testing.T) {
	for _, method := range loginMethods {
		t.Run(method.name, func(t *testing.T) {
			ctx, provider := newLoginContext(t)
			callback := method.start(t, ctx, provider)
			callback.Header.Del("Cookie")
			requireLoginPage(t, method.finish(ctx, callback))

			// The victim has started a login too. The callback link of OVH has nothing from the attacker.
			if method.name != "ovh" {
				callback.Header["Cookie"] = method.start(t, ctx, provider).Header["Cookie"]
				requireLoginPage(t, method.finish(ctx, callback))
			}

			// The attacker leaves out the state, the browser of the victim has none either
			callback.Header.Del("Cookie")
			callback.URL.RawQuery = "code=code"
			requireLoginPage(t, method.finish(ctx, callback))
		})
	}
}

func TestLoginCanceledByTheUser(t *testing.T) {
	ctx, provider := newLoginContext(t)
	callback := googleMethod.start(t, ctx, provider)
	callback.URL.RawQuery = "error=access_denied&state=" + callback.URL.Query().Get("state")
	context.TestForbidden(t, googleMethod.finish(ctx, callback), "login canceled or refused by the provider : access_denied")

	callback = ovhMethod.start(t, ctx, provider)
	provider.canceled = true
	context.TestForbidden(t, ovhMethod.finish(ctx, callback), "login canceled or refused by the provider")
}

// The cookie has to come back with the callback, with and without HTTPS
func TestLoginCookie(t *testing.T) {
	ctx, _ := newLoginContext(t)
	ctx.GetAuthenticator().SecureCookies = true

	rr := httptest.NewRecorder()
	setLoginCookie(ctx, rr, url.Values{"state": {"a b&c"}}, loginTimeout)
	cookie := rr.Result().Cookies()[0]
	require.Equal(t, "/plik", cookie.Path)
	require.Equal(t, 300, cookie.MaxAge)
	require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	require.True(t, cookie.Secure)
	require.True(t, cookie.HttpOnly)

	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(cookie)
	require.Equal(t, "a b&c", getLoginCookie(req).Get("state"))

	// Browsers refuse Secure cookies without HTTPS
	ctx.GetAuthenticator().SecureCookies = false
	rr = httptest.NewRecorder()
	setLoginCookie(ctx, rr, nil, loginTimeout)
	require.False(t, rr.Result().Cookies()[0].Secure)
}

// Someone who changes their GitHub username or their Google address keeps their user
func TestLoginRenamed(t *testing.T) {
	for _, method := range []loginMethod{googleMethod, githubMethod} {
		t.Run(method.name, func(t *testing.T) {
			ctx, provider := newLoginContext(t)
			requireLoggedIn(t, ctx, method.run(t, ctx, provider, method.profile), method.user.ID)

			profile := maps.Clone(method.profile)
			profile["login"], profile["email"] = "jane-doe", "jane-doe@example.com"
			user := requireLoggedIn(t, ctx, method.run(t, ctx, provider, profile), method.user.ID)
			require.Contains(t, user.Login, "jane-doe")
			require.Equal(t, "jane-doe@example.com", user.Email)
		})
	}
}

// A GitHub username or a Google address can later belong to someone else
func TestLoginSomeoneElse(t *testing.T) {
	for _, method := range []loginMethod{googleMethod, githubMethod} {
		t.Run(method.name, func(t *testing.T) {
			ctx, provider := newLoginContext(t)
			user := method.user
			user.ProviderUserID = "5678"
			require.NoError(t, ctx.GetMetadataBackend().CreateUser(&user))
			context.TestForbidden(t, method.run(t, ctx, provider, method.profile), "this username or address belongs to another user")
		})
	}
}

func TestLoginEmailDomain(t *testing.T) {
	for _, method := range []loginMethod{googleMethod, oidcMethod} {
		t.Run(method.name, func(t *testing.T) {
			ctx, provider := newLoginContext(t)
			config := ctx.GetConfig()

			config.GoogleValidDomains = []string{"other.com", "Example.com"}
			config.OIDCValidDomains = config.GoogleValidDomains
			requireLoggedIn(t, ctx, method.run(t, ctx, provider, method.profile), method.user.ID)

			// Existing users are refused too once their domain is not in the list anymore
			config.GoogleValidDomains = []string{"other.com"}
			config.OIDCValidDomains = config.GoogleValidDomains
			context.TestForbidden(t, method.run(t, ctx, provider, method.profile), "unauthorized domain name")

			for _, email := range []string{"", "other.com", "jane@example.com@other.com", "jane@sub.other.com"} {
				profile := maps.Clone(method.profile)
				profile["email"] = email
				context.TestForbidden(t, method.run(t, ctx, provider, profile), "unauthorized domain name")
			}
		})
	}
}
