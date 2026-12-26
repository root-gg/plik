package handlers

import (
	gocontext "context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// The callback link of a login only works in the browser that started it
func TestLoginStartedInAnotherBrowser(t *testing.T) {
	ResetOIDCDiscoveryCache()
	ctx := newTestingContext(common.NewConfiguration())
	config := ctx.GetConfig()
	setupOIDCConfig(config)
	config.GoogleAuthentication, config.GoogleAPIClientID, config.GoogleAPISecret = true, "id", "secret"
	config.GitHubAuthentication, config.GitHubAPIClientID, config.GitHubAPISecret = true, "id", "secret"

	// The providers refuse every code, so that the logins stop right after the check of the cookie
	provider := func(resp http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/token" {
			resp.WriteHeader(http.StatusBadRequest)
			return
		}
		oidcMockHandler(oidcMockOptions{})(resp, req)
	}
	_, shutdown, err := common.StartAPIMockServerCustomPort(common.APIMockServerDefaultPort, http.HandlerFunc(provider))
	defer shutdown()
	require.NoError(t, err, "unable to start mock server")

	type handler func(ctx *context.Context, resp http.ResponseWriter, req *http.Request)
	for name, handlers := range map[string]struct{ login, callback handler }{
		"google": {GoogleLogin, GoogleCallback},
		"github": {GitHubLogin, GitHubCallback},
		"oidc":   {OIDCLogin, OIDCCallback},
	} {
		t.Run(name, func(t *testing.T) {
			start := func() (state string, cookie *http.Cookie) {
				req := httptest.NewRequest("GET", "/auth/"+name+"/login", nil)
				req.Header.Set("Referer", "https://plik.example.com/")
				rr := ctx.NewRecorder(req)
				handlers.login(ctx, rr, req)
				context.TestOK(t, rr)

				providerURL, err := url.Parse(rr.Body.String())
				require.NoError(t, err)
				require.Len(t, rr.Result().Cookies(), 1)
				return providerURL.Query().Get("state"), rr.Result().Cookies()[0]
			}
			finish := func(state string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
				req := httptest.NewRequest("GET", "/auth/"+name+"/callback?code=code&state="+url.QueryEscape(state), nil)
				reqCtx := gocontext.WithValue(req.Context(), googleEndpointContextKey, oauth2TestEndpoint)
				req = req.WithContext(gocontext.WithValue(reqCtx, githubEndpointContextKey, oauth2TestEndpoint))
				for _, cookie := range cookies {
					req.AddCookie(cookie)
				}
				rr := ctx.NewRecorder(req)
				handlers.callback(ctx, rr, req)
				return rr
			}

			state, cookie := start()
			_, otherCookie := start()
			context.TestForbidden(t, finish(state), "this login wasn't started in this browser, please try again")
			context.TestForbidden(t, finish(state, otherCookie), "this login wasn't started in this browser, please try again")
			require.Contains(t, finish(state, cookie).Body.String(), "token", "the browser that started the login can't finish it")
		})
	}
}
