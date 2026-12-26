package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/root-gg/plik/server/context"
)

// The claims come from the id_token and from the userinfo, which wins when both have one
func TestOIDCLoginClaims(t *testing.T) {
	ctx, provider := newLoginContext(t)
	provider.idToken = jwt.MapClaims{"sub": "1234", "email": "old@example.com", "given_name": "Jane", "family_name": "Doe"}

	rr := oidcMethod.run(t, ctx, provider, map[string]any{"email": "jane@example.com"})
	user := requireLoggedIn(t, ctx, rr, "oidc:1234")
	require.Equal(t, "1234", user.Login, "the login is the ID without a preferred_username")
	require.Equal(t, "jane@example.com", user.Email)
	require.Equal(t, "Jane Doe", user.Name)

	rr = oidcMethod.run(t, ctx, provider, map[string]any{"sub": "5678"})
	context.TestForbidden(t, rr, "OIDC authentication error")

	// Some providers don't send a sub
	provider.idToken = nil
	rr = oidcMethod.run(t, ctx, provider, map[string]any{"email": "jane@example.com"})
	requireLoggedIn(t, ctx, rr, "oidc:jane@example.com")
}

func TestOIDCLoginInvalidIDToken(t *testing.T) {
	ctx, provider := newLoginContext(t)
	provider.idToken = jwt.MapClaims{"sub": 1234}
	context.TestInternalServerError(t, oidcMethod.run(t, ctx, provider, oidcMethod.profile), "unable to parse OIDC id_token")
}

func TestOIDCLoginRequireVerifiedEmail(t *testing.T) {
	ctx, provider := newLoginContext(t)
	ctx.GetConfig().OIDCRequireVerifiedEmail = true

	// AWS Cognito and some Entra configurations send a string
	for _, verified := range []any{true, "true", "True", 1} {
		provider.idToken = jwt.MapClaims{"sub": "1234", "email_verified": verified}
		requireLoggedIn(t, ctx, oidcMethod.run(t, ctx, provider, oidcMethod.profile), "oidc:1234")
	}
	for _, verified := range []any{false, "false", 0, nil, []string{}} {
		provider.idToken = jwt.MapClaims{"sub": "1234", "email_verified": verified}
		context.TestForbidden(t, oidcMethod.run(t, ctx, provider, oidcMethod.profile), "email is not verified")
	}

	// The userinfo wins over the id_token
	provider.idToken = jwt.MapClaims{"sub": "1234", "email_verified": true}
	rr := oidcMethod.run(t, ctx, provider, map[string]any{"sub": "1234", "email_verified": false})
	context.TestForbidden(t, rr, "email is not verified")
}

func TestInitOIDCDiscovery(t *testing.T) {
	document := map[string]string{"authorization_endpoint": "/authorize", "token_endpoint": "/token"}
	server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/realm/.well-known/openid-configuration" {
			resp.WriteHeader(http.StatusNotFound)
		}
		_ = json.NewEncoder(resp).Encode(document)
	}))
	defer server.Close()

	require.ErrorContains(t, InitOIDCDiscovery(server.URL), "status 404")
	require.ErrorContains(t, InitOIDCDiscovery(server.URL+"/realm"), "missing required endpoints")
	document["userinfo_endpoint"] = "/userinfo"
	require.NoError(t, InitOIDCDiscovery(server.URL+"/realm/"))
	require.Equal(t, oauth2.Endpoint{AuthURL: "/authorize", TokenURL: "/token"}, oidcEndpoint)
	require.Equal(t, "/userinfo", oidcProfileURL)
}
