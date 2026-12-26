package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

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

func TestDiscoverOIDCCache(t *testing.T) {
	ResetOIDCDiscoveryCache()

	var fetchCount atomic.Int32
	handler := func(resp http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/.well-known/openid-configuration" {
			fetchCount.Add(1)
			responseBody, _ := json.Marshal(oidcDiscovery{"/authorize", "/token", "/userinfo"})
			resp.Header().Set("Content-Type", "application/json")
			resp.Write(responseBody)
			return
		}
		resp.WriteHeader(http.StatusInternalServerError)
	}

	server := httptest.NewServer(http.HandlerFunc(handler))
	defer server.Close()
	providerURL := server.URL

	// First call: cache miss, should fetch
	d1, err := discoverOIDC(providerURL)
	require.NoError(t, err)
	require.NotNil(t, d1)
	require.Equal(t, int32(1), fetchCount.Load(), "expected one fetch on cache miss")

	// Second call: cache hit, no fetch
	d2, err := discoverOIDC(providerURL)
	require.NoError(t, err)
	require.Equal(t, d1, d2)
	require.Equal(t, int32(1), fetchCount.Load(), "expected no additional fetch on cache hit")

	// Expire cache manually
	oidcDiscoveryMu.Lock()
	oidcDiscoveryCache.fetchedAt = time.Now().Add(-2 * oidcDiscoveryCacheTTL)
	oidcDiscoveryMu.Unlock()

	// Third call: stale-while-revalidate returns stale value, triggers background refresh
	d3, err := discoverOIDC(providerURL)
	require.NoError(t, err)
	require.NotNil(t, d3)

	// Wait for background goroutine to complete the refresh
	require.Eventually(t, func() bool {
		return fetchCount.Load() == int32(2)
	}, 5*time.Second, 10*time.Millisecond, "expected background re-fetch after cache expiry")

	// Fourth call: should return fresh cached value without another fetch
	d4, err := discoverOIDC(providerURL)
	require.NoError(t, err)
	require.NotNil(t, d4)
	require.Equal(t, int32(2), fetchCount.Load(), "expected no additional fetch after refresh")
}
