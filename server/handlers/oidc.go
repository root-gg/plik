package handlers

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// Set by InitOIDCDiscovery
var oidcEndpoint oauth2.Endpoint
var oidcProfileURL string

// InitOIDCDiscovery reads the endpoints of the provider, once, when Plik starts.
// Plik doesn't start if the provider can't be reached.
func InitOIDCDiscovery(providerURL string) error {
	req, err := http.NewRequest(http.MethodGet, strings.TrimRight(providerURL, "/")+"/.well-known/openid-configuration", nil)
	if err != nil {
		return err
	}

	var discovery struct {
		AuthorizationEndpoint string `json:"authorization_endpoint"`
		TokenEndpoint         string `json:"token_endpoint"`
		UserinfoEndpoint      string `json:"userinfo_endpoint"`
	}
	if err := callProvider(req, &discovery); err != nil {
		return fmt.Errorf("unable to read the OIDC discovery document : %s", err)
	}
	if discovery.AuthorizationEndpoint == "" || discovery.TokenEndpoint == "" || discovery.UserinfoEndpoint == "" {
		return fmt.Errorf("OIDC discovery document missing required endpoints")
	}

	oidcEndpoint = oauth2.Endpoint{AuthURL: discovery.AuthorizationEndpoint, TokenURL: discovery.TokenEndpoint}
	oidcProfileURL = discovery.UserinfoEndpoint
	return nil
}

func oidcOAuthConfig(config *common.Configuration) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     config.OIDCClientID,
		ClientSecret: config.OIDCClientSecret,
		Endpoint:     oidcEndpoint,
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

	startOAuthLogin(ctx, resp, oidcOAuthConfig(config), "/auth/oidc/callback")
}

// OIDCCallback authenticate OIDC user.
func OIDCCallback(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	config := ctx.GetConfig()
	if !config.OIDCAuthentication {
		ctx.BadRequest("OIDC authentication is disabled")
		return
	}

	token := finishOAuthLogin(ctx, resp, req, oidcOAuthConfig(config))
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
	if err := callProviderWithToken(req, oidcProfileURL, token, &claims); err != nil {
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
