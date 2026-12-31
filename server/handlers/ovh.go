package handlers

import (
	"bytes"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

type ovhUserConsentResponse struct {
	ValidationURL string `json:"validationUrl"`
	ConsumerKey   string `json:"consumerKey"`
}

type ovhUserResponse struct {
	Nichandle string `json:"nichandle"`
	Email     string `json:"email"`
	FirstName string `json:"firstname"`
	LastName  string `json:"name"`
}

// OvhLogin return OVH api user consent URL.
func OvhLogin(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	config := ctx.GetConfig()
	if !config.OvhAuthentication {
		ctx.BadRequest("OVH authentication is disabled")
		return
	}

	redirectURL, err := getRedirectURL(ctx, "/auth/ovh/callback")
	if err != nil {
		ctx.Error(err)
		return
	}

	// Ask OVH for a key to read the profile of the user, it works once the user has accepted
	body, err := json.Marshal(map[string]any{
		"accessRules": []map[string]string{{"method": "GET", "path": "/me"}},
		"redirection": redirectURL,
	})
	if err != nil {
		ctx.InternalServerError("unable to create OVH API request", err)
		return
	}
	ovhReq, err := http.NewRequest("POST", config.OvhAPIEndpoint+"/auth/credential", bytes.NewReader(body))
	if err != nil {
		ctx.InternalServerError("unable to create OVH API request", err)
		return
	}
	ovhReq.Header.Set("X-Ovh-Application", config.OvhAPIKey)
	ovhReq.Header.Set("Content-Type", "application/json")

	var consent ovhUserConsentResponse
	if err := callProvider(ovhReq, &consent); err != nil {
		ctx.InternalServerError("unable to get the consent URL from OVH", err)
		return
	}

	setLoginCookie(ctx, resp, url.Values{"consumerKey": {consent.ConsumerKey}}, loginTimeout)
	_, _ = resp.Write([]byte(consent.ValidationURL))
}

// OvhCallback authenticate OVH user.
func OvhCallback(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	config := ctx.GetConfig()
	if !config.OvhAuthentication {
		ctx.BadRequest("OVH authentication is disabled")
		return
	}

	consumerKey := getLoginCookie(req).Get("consumerKey")
	if consumerKey == "" {
		redirectToLogin(ctx, resp, req)
		return
	}

	profileURL := config.OvhAPIEndpoint + "/me"
	ovhReq, err := http.NewRequest("GET", profileURL, nil)
	if err != nil {
		ctx.InternalServerError("unable to create OVH API request", err)
		return
	}

	// Sign the request. The empty field is the body.
	timestamp := time.Now().Unix()
	signature := sha1.Sum(fmt.Appendf(nil, "%s+%s+GET+%s++%d", config.OvhAPISecret, consumerKey, profileURL, timestamp))
	ovhReq.Header.Set("X-Ovh-Application", config.OvhAPIKey)
	ovhReq.Header.Set("X-Ovh-Timestamp", fmt.Sprintf("%d", timestamp))
	ovhReq.Header.Set("X-Ovh-Consumer", consumerKey)
	ovhReq.Header.Set("X-Ovh-Signature", fmt.Sprintf("$1$%x", signature))

	var profile ovhUserResponse
	if err := callProvider(ovhReq, &profile); err != nil {
		// OVH also sends back a user who cancels, and then refuses the consumer key
		if httpErr, ok := err.(*common.HTTPError); ok && httpErr.StatusCode == http.StatusForbidden {
			ctx.Forbidden("login canceled or refused by the provider")
			return
		}
		ctx.InternalServerError("unable to get user info from OVH", err)
		return
	}

	user := common.NewUser(common.ProviderOVH, profile.Nichandle)
	user.Login = profile.Nichandle
	user.Name = strings.TrimSpace(profile.FirstName + " " + profile.LastName)
	user.Email = profile.Email
	loginUser(ctx, resp, req, user)
}
