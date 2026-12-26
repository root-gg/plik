package handlers

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"

	"github.com/root-gg/logger"
	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

type oidcDiscovery struct {
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
}

const oidcDiscoveryCacheTTL = 1 * time.Hour

type oidcDiscoveryEntry struct {
	discovery   *oidcDiscovery
	providerURL string
	fetchedAt   time.Time
}

var (
	oidcDiscoveryCache      *oidcDiscoveryEntry
	oidcDiscoveryMu         sync.Mutex
	oidcDiscoveryRefreshing bool
	oidcLog                 *logger.Logger
)

func fetchOIDCDiscovery(providerURL string) (*oidcDiscovery, error) {
	req, err := http.NewRequest(http.MethodGet, strings.TrimRight(providerURL, "/")+"/.well-known/openid-configuration", nil)
	if err != nil {
		return nil, err
	}

	var discovery oidcDiscovery
	if err := callProvider(req, &discovery); err != nil {
		return nil, fmt.Errorf("unable to read the OIDC discovery document : %s", err)
	}
	if discovery.AuthorizationEndpoint == "" || discovery.TokenEndpoint == "" || discovery.UserinfoEndpoint == "" {
		return nil, fmt.Errorf("OIDC discovery document missing required endpoints")
	}

	return &discovery, nil
}

// InitOIDCDiscovery fetches the OIDC discovery document at startup.
// Fails fast if the provider is unreachable or misconfigured.
func InitOIDCDiscovery(providerURL string, log *logger.Logger) error {
	oidcDiscoveryMu.Lock()
	oidcLog = log
	oidcDiscoveryMu.Unlock()
	_, err := discoverOIDC(providerURL)
	return err
}

// discoverOIDC fetches and caches the OIDC discovery document.
// Stale-while-revalidate: returns stale cached value immediately while
// a single background goroutine refreshes. Only the cold start (no cache)
// fetches synchronously.
func discoverOIDC(providerURL string) (*oidcDiscovery, error) {
	oidcDiscoveryMu.Lock()
	cached := oidcDiscoveryCache
	if cached != nil && cached.providerURL == providerURL {
		if time.Since(cached.fetchedAt) < oidcDiscoveryCacheTTL {
			oidcDiscoveryMu.Unlock()
			return cached.discovery, nil
		}
		// Stale: return immediately, trigger single background refresh
		if !oidcDiscoveryRefreshing {
			oidcDiscoveryRefreshing = true
			go refreshOIDCDiscovery(providerURL)
		}
		oidcDiscoveryMu.Unlock()
		return cached.discovery, nil
	}
	oidcDiscoveryMu.Unlock()

	// Cold start: synchronous fetch
	discovery, err := fetchOIDCDiscovery(providerURL)
	if err != nil {
		return nil, err
	}

	oidcDiscoveryMu.Lock()
	oidcDiscoveryCache = &oidcDiscoveryEntry{
		discovery:   discovery,
		providerURL: providerURL,
		fetchedAt:   time.Now(),
	}
	oidcDiscoveryMu.Unlock()

	return discovery, nil
}

func refreshOIDCDiscovery(providerURL string) {
	discovery, err := fetchOIDCDiscovery(providerURL)
	oidcDiscoveryMu.Lock()
	defer oidcDiscoveryMu.Unlock()
	oidcDiscoveryRefreshing = false
	if err != nil {
		if oidcLog != nil {
			oidcLog.Warningf("OIDC discovery background refresh failed: %s", err)
		}
		return
	}
	oidcDiscoveryCache = &oidcDiscoveryEntry{
		discovery:   discovery,
		providerURL: providerURL,
		fetchedAt:   time.Now(),
	}
}

// ResetOIDCDiscoveryCache resets the cached OIDC discovery document (for testing)
func ResetOIDCDiscoveryCache() {
	oidcDiscoveryMu.Lock()
	defer oidcDiscoveryMu.Unlock()
	oidcDiscoveryCache = nil
	oidcDiscoveryRefreshing = false
}

func oidcOAuthConfig(config *common.Configuration, discovery *oidcDiscovery) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     config.OIDCClientID,
		ClientSecret: config.OIDCClientSecret,
		Endpoint:     oauth2.Endpoint{AuthURL: discovery.AuthorizationEndpoint, TokenURL: discovery.TokenEndpoint},
		Scopes:       []string{"openid", "email", "profile"},
	}
}

// oidcClaims is what the provider says about the user, in the id_token and in the userinfo
type oidcClaims struct {
	Sub               string   `json:"sub"`
	Email             string   `json:"email"`
	EmailVerified     oidcBool `json:"email_verified"`
	Name              string   `json:"name"`
	GivenName         string   `json:"given_name"`
	FamilyName        string   `json:"family_name"`
	PreferredUsername string   `json:"preferred_username"`
	Picture           string   `json:"picture"`
}

// oidcBool is a boolean that some providers send as a string (AWS Cognito, some Entra configurations)
type oidcBool bool

// UnmarshalJSON reads true, "true" or 1, anything else is false
func (b *oidcBool) UnmarshalJSON(data []byte) error {
	value, _ := strconv.ParseBool(strings.Trim(string(data), `"`))
	*b = oidcBool(value)
	return nil
}

// readIDToken reads the claims of the id_token, if the provider sent one.
// Its signature is not verified: it comes straight from the provider.
func readIDToken(token *oauth2.Token, claims *oidcClaims) error {
	idToken, _ := token.Extra("id_token").(string)
	if idToken == "" {
		return nil
	}

	payload := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(idToken, payload); err != nil {
		return err
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, claims)
}

// OIDCLogin return OIDC provider user consent URL.
func OIDCLogin(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	config := ctx.GetConfig()
	if !config.OIDCAuthentication {
		ctx.BadRequest("OIDC authentication is disabled")
		return
	}

	discovery, err := discoverOIDC(config.OIDCProviderURL)
	if err != nil {
		ctx.InternalServerError("unable to discover OIDC endpoints", err)
		return
	}

	startOAuthLogin(ctx, resp, oidcOAuthConfig(config, discovery), "/auth/oidc/callback")
}

// OIDCCallback authenticate OIDC user.
func OIDCCallback(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	config := ctx.GetConfig()
	if !config.OIDCAuthentication {
		ctx.BadRequest("OIDC authentication is disabled")
		return
	}

	discovery, err := discoverOIDC(config.OIDCProviderURL)
	if err != nil {
		ctx.InternalServerError("unable to discover OIDC endpoints", err)
		return
	}

	token := finishOAuthLogin(ctx, req, oidcOAuthConfig(config, discovery))
	if token == nil {
		return
	}

	var claims oidcClaims
	if err := readIDToken(token, &claims); err != nil {
		ctx.InternalServerError("unable to parse OIDC id_token", err)
		return
	}
	idTokenSub := claims.Sub

	// The userinfo replaces the claims of the id_token that it also has
	if err := callProviderWithToken(req, discovery.UserinfoEndpoint, token, &claims); err != nil {
		ctx.InternalServerError("unable to get user info from OIDC", err)
		return
	}

	// OIDC Core 5.3.4: sub from id_token and userinfo MUST be identical
	if idTokenSub != "" && idTokenSub != claims.Sub {
		ctx.GetLogger().Warningf("OIDC sub mismatch between id_token (%s) and userinfo (%s)", idTokenSub, claims.Sub)
		ctx.Forbidden("OIDC authentication error")
		return
	}

	if config.OIDCRequireVerifiedEmail && !bool(claims.EmailVerified) {
		ctx.Forbidden("email is not verified")
		return
	}

	if !checkEmailDomain(ctx, claims.Email, config.OIDCValidDomains) {
		return
	}

	id := cmp.Or(claims.Sub, claims.Email)
	user := common.NewUser(common.ProviderOIDC, id)
	user.Login = cmp.Or(claims.PreferredUsername, id)
	user.Name = cmp.Or(claims.Name, strings.TrimSpace(claims.GivenName+" "+claims.FamilyName))
	user.Email = claims.Email
	user.ProfilePicture = claims.Picture
	loginUser(ctx, resp, req, user)
}
