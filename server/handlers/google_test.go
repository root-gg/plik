package handlers

import (
	"bytes"
	gocontext "context"
	"encoding/json"
	"io"
	"net/http"

	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	api_oauth2 "google.golang.org/api/oauth2/v2"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

var oauth2TestEndpoint = oauth2.Endpoint{
	AuthURL:  "http://127.0.0.1:" + strconv.Itoa(common.APIMockServerDefaultPort),
	TokenURL: "http://127.0.0.1:" + strconv.Itoa(common.APIMockServerDefaultPort) + "/token",
}

func TestGoogleLogin(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_app_id"
	ctx.GetConfig().GoogleAPISecret = "google_app_secret"

	req, err := http.NewRequest("GET", "/auth/google/login", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	origin := "https://plik.root.gg"
	req.Header.Set("referer", origin)

	rr := ctx.NewRecorder(req)
	GoogleLogin(ctx, rr, req)

	context.TestOK(t, rr)

	respBody, err := io.ReadAll(rr.Body)
	require.NoError(t, err, "unable to read response body")
	require.NotEqual(t, 0, len(respBody), "invalid empty response body")

	URL, err := url.Parse(string(respBody))
	require.NoError(t, err, "unable to parse google auth url")

	state, err := jwt.Parse(URL.Query().Get("state"), func(token *jwt.Token) (any, error) {
		// Verify signing algorithm
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			t.Fatalf("Unexpected siging method : %v", token.Header["alg"])
		}

		// Verify expiration data
		if expire, ok := token.Claims.(jwt.MapClaims)["expire"]; ok {
			if _, ok = expire.(float64); ok {
				if time.Now().Unix() > (int64)(expire.(float64)) {
					t.Fatal("state expired")
				}
			} else {
				t.Fatal("invalid state expiration date")
			}
		} else {
			t.Fatal("Missing state expiration date")
		}

		return []byte(ctx.GetConfig().GoogleAPISecret), nil
	})
	require.NoError(t, err, "invalid oauth2 state")

	require.Equal(t, origin+"/auth/google/callback", state.Claims.(jwt.MapClaims)["redirectURL"].(string), "invalid state origin")

	// PKCE: code_challenge and method must be present in the auth URL
	require.NotEmpty(t, URL.Query().Get("code_challenge"), "code_challenge must be present in auth URL")
	require.Equal(t, "S256", URL.Query().Get("code_challenge_method"), "code_challenge_method must be S256")

	// PKCE: verifier must be embedded in the state JWT
	require.NotEmpty(t, state.Claims.(jwt.MapClaims)["pkceVerifier"], "pkceVerifier must be present in state JWT")
}

func TestGoogleLoginAuthDisabled(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureDisabled
	ctx.GetConfig().GoogleAuthentication = false

	req, err := http.NewRequest("GET", "/auth/google/login", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GoogleLogin(ctx, rr, req)

	context.TestBadRequest(t, rr, "authentication is disabled")
}

func TestGoogleLoginGoogleAuthDisabled(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = false

	req, err := http.NewRequest("GET", "/auth/google/login", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	req.Header.Set("referer", "http://plik.root.gg")

	rr := ctx.NewRecorder(req)
	GoogleLogin(ctx, rr, req)

	context.TestBadRequest(t, rr, "Google authentication is disabled")
}

func TestGoogleLoginMissingCredentials(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true

	req, err := http.NewRequest("GET", "/auth/google/login", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	req.Header.Set("referer", "http://plik.root.gg")

	rr := ctx.NewRecorder(req)
	GoogleLogin(ctx, rr, req)

	context.TestInternalServerError(t, rr, "missing Google API credentials")
}

func TestGoogleLoginMissingReferer(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_app_id"
	ctx.GetConfig().GoogleAPISecret = "google_app_secret"

	req, err := http.NewRequest("GET", "/auth/google/login", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GoogleLogin(ctx, rr, req)

	context.TestBadRequest(t, rr, "missing referer header")
}

func TestGoogleCallback(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_api_client_id"
	ctx.GetConfig().GoogleAPISecret = "google_api_secret"

	/* Generate state */
	state := jwt.New(jwt.SigningMethodHS256)
	state.Claims.(jwt.MapClaims)["redirectURL"] = "https://plik.root.gg/auth/google/callback"
	state.Claims.(jwt.MapClaims)["expire"] = time.Now().Add(time.Minute * 5).Unix()

	oauthToken := struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int32  `json:"expires_in"`
	}{
		AccessToken:  "access_token",
		TokenType:    "token_type",
		RefreshToken: "refresh_token",
		ExpiresIn:    int32(time.Now().Add(5 * time.Minute).Unix()),
	}

	googleUser := api_oauth2.Userinfo{
		Id:      "plik",
		Email:   "plik@root.gg",
		Name:    "plik.root.gg",
		Picture: "https://lh3.googleusercontent.com/photo.jpg",
	}

	user := common.NewUser("google", "plik")
	user.Login = googleUser.Email
	user.Name = googleUser.Email
	user.Email = googleUser.Email
	err := ctx.GetMetadataBackend().CreateUser(user)
	require.NoError(t, err, "unable to create test user")

	handler := func(resp http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/token" {
			responseBody, err := json.Marshal(oauthToken)
			require.NoError(t, err, "unable to marshal oauth token")
			resp.Header().Set("Content-Type", "application/json")
			resp.Write(responseBody)
			return
		}
		if req.URL.Path == "/oauth2/v2/userinfo" {
			responseBody, err := json.Marshal(googleUser)
			require.NoError(t, err, "unable to marshal oauth token")
			resp.Header().Set("Content-Type", "application/json")
			resp.Write(responseBody)
			return
		}
		resp.WriteHeader(http.StatusInternalServerError)
	}

	_, shutdown, err := common.StartAPIMockServerCustomPort(common.APIMockServerDefaultPort, http.HandlerFunc(handler))
	defer shutdown()
	require.NoError(t, err, "unable to start OVH api mock server")

	/* Sign state */
	b64state, err := state.SignedString([]byte(ctx.GetConfig().GoogleAPISecret))
	require.NoError(t, err, "unable to sign state")

	req, err := http.NewRequest("GET", "/auth/google/login?code=code&state="+url.QueryEscape(b64state), bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")
	req.AddCookie(&http.Cookie{Name: loginCookieName, Value: b64state})

	req = req.WithContext(gocontext.WithValue(gocontext.TODO(), googleEndpointContextKey, oauth2TestEndpoint))

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	// Check the status code is what we expect.
	require.Equal(t, 302, rr.Code, "handler returned wrong status code")

	respBody, err := io.ReadAll(rr.Body)
	require.NoError(t, err, "unable to read response body")
	require.NotEqual(t, 0, len(respBody), "invalid empty response body")

	var sessionCookie string
	var xsrfCookie string
	a := rr.Result().Cookies()
	require.NotEmpty(t, a)
	for _, cookie := range rr.Result().Cookies() {
		if cookie.Name == "plik-session" {
			sessionCookie = cookie.Value
		}
		if cookie.Name == "plik-xsrf" {
			xsrfCookie = cookie.Value
		}
	}

	require.NotEqual(t, "", sessionCookie, "missing plik session cookie")
	require.NotEqual(t, "", xsrfCookie, "missing plik xsrf cookie")

	// Verify that user fields were updated on re-login
	updated, err := ctx.GetMetadataBackend().GetUser(common.GetUserID(common.ProviderGoogle, googleUser.Email))
	require.NoError(t, err)
	require.NotNil(t, updated, "missing user")
	require.Equal(t, googleUser.Name, updated.Name, "user name not updated on re-login")
	require.Equal(t, googleUser.Picture, updated.ProfilePicture, "user profile picture not updated on re-login")
	require.Equal(t, googleUser.Id, updated.ProviderUserID, "provider user ID not saved on re-login")

	// Someone else now has the same address
	googleUser.Id = "someone else"
	rr = ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)
	context.TestForbidden(t, rr, "this Google address used to belong to someone else")
}

func TestGoogleCallbackAuthDisabled(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureDisabled

	req, err := http.NewRequest("GET", "/auth/google/callback", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	req.Header.Set("referer", "http://plik.root.gg")

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	context.TestBadRequest(t, rr, "authentication is disabled")
}

func TestGoogleCallbackMissingGoogleAuthParams(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled

	req, err := http.NewRequest("GET", "/auth/google/login", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	req.Header.Set("referer", "http://plik.root.gg")

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	context.TestBadRequest(t, rr, "Google authentication is disabled")
}

func TestGoogleCallbackMissingCode(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_api_client_id"
	ctx.GetConfig().GoogleAPISecret = "google_api_secret"

	req, err := http.NewRequest("GET", "/auth/google/login", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	context.TestBadRequest(t, rr, "missing oauth2 authorization code")
}

func TestGoogleCallbackMissingState(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_api_client_id"
	ctx.GetConfig().GoogleAPISecret = "google_api_secret"

	req, err := http.NewRequest("GET", "/auth/google/login?code=code", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	context.TestBadRequest(t, rr, "missing oauth2 authorization state")
}

func TestGoogleCallbackInvalidState(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_api_client_id"
	ctx.GetConfig().GoogleAPISecret = "google_api_secret"

	req, err := http.NewRequest("GET", "/auth/google/login?code=code&state=state", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	context.TestBadRequest(t, rr, "invalid oauth2 state")
}

func TestGoogleCallbackExpiredState(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_api_client_id"
	ctx.GetConfig().GoogleAPISecret = "google_api_secret"

	/* Generate state */
	state := jwt.New(jwt.SigningMethodHS256)
	state.Claims.(jwt.MapClaims)["expire"] = time.Now().Add(-time.Minute * 5).Unix()

	/* Sign state */
	b64state, err := state.SignedString([]byte(ctx.GetConfig().GoogleAPISecret))
	require.NoError(t, err, "unable to sign state")

	req, err := http.NewRequest("GET", "/auth/google/login?code=code&state="+url.QueryEscape(b64state), bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	context.TestBadRequest(t, rr, "invalid oauth2 state")
}

func TestGoogleCallbackInvalidStateExpirationDate(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_api_client_id"
	ctx.GetConfig().GoogleAPISecret = "google_api_secret"

	/* Generate state */
	state := jwt.New(jwt.SigningMethodHS256)
	state.Claims.(jwt.MapClaims)["expire"] = "invalid expiration date"

	/* Sign state */
	b64state, err := state.SignedString([]byte(ctx.GetConfig().GoogleAPISecret))
	require.NoError(t, err, "unable to sign state")

	req, err := http.NewRequest("GET", "/auth/google/login?code=code&state="+url.QueryEscape(b64state), bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	context.TestBadRequest(t, rr, "invalid oauth2 state")
}

func TestGoogleCallbackMissingStateExpirationDate(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_api_client_id"
	ctx.GetConfig().GoogleAPISecret = "google_api_secret"

	/* Generate state */
	state := jwt.New(jwt.SigningMethodHS256)

	/* Sign state */
	b64state, err := state.SignedString([]byte(ctx.GetConfig().GoogleAPISecret))
	require.NoError(t, err, "unable to sign state")

	req, err := http.NewRequest("GET", "/auth/google/login?code=code&state="+url.QueryEscape(b64state), bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	context.TestBadRequest(t, rr, "invalid oauth2 state")
}

func TestGoogleCallbackMissingOrigin(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_api_client_id"
	ctx.GetConfig().GoogleAPISecret = "google_api_secret"

	/* Generate state */
	state := jwt.New(jwt.SigningMethodHS256)
	state.Claims.(jwt.MapClaims)["expire"] = time.Now().Add(time.Minute * 5).Unix()

	/* Sign state */
	b64state, err := state.SignedString([]byte(ctx.GetConfig().GoogleAPISecret))
	require.NoError(t, err, "unable to sign state")

	req, err := http.NewRequest("GET", "/auth/google/login?code=code&state="+url.QueryEscape(b64state), bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")
	req.AddCookie(&http.Cookie{Name: loginCookieName, Value: b64state})

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	context.TestBadRequest(t, rr, "invalid oauth2 state")
}

func TestGoogleCallbackInvalidRedirectURL(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_api_client_id"
	ctx.GetConfig().GoogleAPISecret = "google_api_secret"

	/* Generate state */
	state := jwt.New(jwt.SigningMethodHS256)
	state.Claims.(jwt.MapClaims)["redirectURL"] = -1
	state.Claims.(jwt.MapClaims)["expire"] = time.Now().Add(time.Minute * 5).Unix()

	/* Sign state */
	b64state, err := state.SignedString([]byte(ctx.GetConfig().GoogleAPISecret))
	require.NoError(t, err, "unable to sign state")

	req, err := http.NewRequest("GET", "/auth/google/login?code=code&state="+url.QueryEscape(b64state), bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")
	req.AddCookie(&http.Cookie{Name: loginCookieName, Value: b64state})

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	context.TestBadRequest(t, rr, "invalid oauth2 state")
}

func TestGoogleCallbackNoApi(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_api_client_id"
	ctx.GetConfig().GoogleAPISecret = "google_api_secret"

	/* Generate state */
	state := jwt.New(jwt.SigningMethodHS256)
	state.Claims.(jwt.MapClaims)["redirectURL"] = "https://plik.root.gg/auth/google/callback"
	state.Claims.(jwt.MapClaims)["expire"] = time.Now().Add(time.Minute * 5).Unix()

	/* Sign state */
	b64state, err := state.SignedString([]byte(ctx.GetConfig().GoogleAPISecret))
	require.NoError(t, err, "unable to sign state")

	req, err := http.NewRequest("GET", "/auth/google/login?code=code&state="+url.QueryEscape(b64state), bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")
	req.AddCookie(&http.Cookie{Name: loginCookieName, Value: b64state})

	req = req.WithContext(gocontext.WithValue(gocontext.TODO(), googleEndpointContextKey, oauth2TestEndpoint))

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)
	context.TestInternalServerError(t, rr, "unable to get user info from Google API")
}

func TestGoogleCallbackCreateUser(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_api_client_id"
	ctx.GetConfig().GoogleAPISecret = "google_api_secret"

	/* Generate state */
	state := jwt.New(jwt.SigningMethodHS256)
	state.Claims.(jwt.MapClaims)["redirectURL"] = "https://plik.root.gg/auth/google/callback"
	state.Claims.(jwt.MapClaims)["expire"] = time.Now().Add(time.Minute * 5).Unix()

	oauthToken := struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int32  `json:"expires_in"`
	}{
		AccessToken:  "access_token",
		TokenType:    "token_type",
		RefreshToken: "refresh_token",
		ExpiresIn:    int32(time.Now().Add(5 * time.Minute).Unix()),
	}

	googleUser := api_oauth2.Userinfo{
		Id:      "plik",
		Email:   "plik@root.gg",
		Name:    "plik.root.gg",
		Picture: "https://lh3.googleusercontent.com/photo.jpg",
	}

	handler := func(resp http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/token" {
			responseBody, err := json.Marshal(oauthToken)
			require.NoError(t, err, "unable to marshal oauth token")
			resp.Header().Set("Content-Type", "application/json")
			resp.Write(responseBody)
			return
		}
		if req.URL.Path == "/oauth2/v2/userinfo" {
			responseBody, err := json.Marshal(googleUser)
			require.NoError(t, err, "unable to marshal oauth token")
			resp.Header().Set("Content-Type", "application/json")
			resp.Write(responseBody)
			return
		}
		resp.WriteHeader(http.StatusInternalServerError)
	}

	_, shutdown, err := common.StartAPIMockServerCustomPort(common.APIMockServerDefaultPort, http.HandlerFunc(handler))
	defer shutdown()
	require.NoError(t, err, "unable to start OVH api mock server")

	/* Sign state */
	b64state, err := state.SignedString([]byte(ctx.GetConfig().GoogleAPISecret))
	require.NoError(t, err, "unable to sign state")

	req, err := http.NewRequest("GET", "/auth/google/login?code=code&state="+url.QueryEscape(b64state), bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")
	req.AddCookie(&http.Cookie{Name: loginCookieName, Value: b64state})

	req = req.WithContext(gocontext.WithValue(gocontext.TODO(), googleEndpointContextKey, oauth2TestEndpoint))

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	// Check the status code is what we expect.
	require.Equal(t, 302, rr.Code, "handler returned wrong status code")

	respBody, err := io.ReadAll(rr.Body)
	require.NoError(t, err, "unable to read response body")
	require.NotEqual(t, 0, len(respBody), "invalid empty response body")

	var sessionCookie string
	var xsrfCookie string
	a := rr.Result().Cookies()
	require.NotEmpty(t, a)
	for _, cookie := range rr.Result().Cookies() {
		if cookie.Name == "plik-session" {
			sessionCookie = cookie.Value
		}
		if cookie.Name == "plik-xsrf" {
			xsrfCookie = cookie.Value
		}
	}

	require.NotEqual(t, "", sessionCookie, "missing plik session cookie")
	require.NotEqual(t, "", xsrfCookie, "missing plik xsrf cookie")

	user, err := ctx.GetMetadataBackend().GetUser("google:plik@root.gg")
	require.NotNil(t, user, "missing user")
	require.Equal(t, googleUser.Email, user.Email, "invalid user email")
	require.Equal(t, googleUser.Name, user.Name, "invalid user name")
	require.Equal(t, googleUser.Picture, user.ProfilePicture, "invalid user profile picture")
}
func TestGoogleCallbackCreateUserNotWhitelisted(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	ctx.SetWhitelisted(false)

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_api_client_id"
	ctx.GetConfig().GoogleAPISecret = "google_api_secret"

	/* Generate state */
	state := jwt.New(jwt.SigningMethodHS256)
	state.Claims.(jwt.MapClaims)["redirectURL"] = "https://plik.root.gg/auth/google/callback"
	state.Claims.(jwt.MapClaims)["expire"] = time.Now().Add(time.Minute * 5).Unix()

	oauthToken := struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int32  `json:"expires_in"`
	}{
		AccessToken:  "access_token",
		TokenType:    "token_type",
		RefreshToken: "refresh_token",
		ExpiresIn:    int32(time.Now().Add(5 * time.Minute).Unix()),
	}

	googleUser := api_oauth2.Userinfo{
		Id:    "plik",
		Email: "plik@root.gg",
		Name:  "plik.root.gg",
	}

	handler := func(resp http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/token" {
			responseBody, err := json.Marshal(oauthToken)
			require.NoError(t, err, "unable to marshal oauth token")
			resp.Header().Set("Content-Type", "application/json")
			resp.Write(responseBody)
			return
		}
		if req.URL.Path == "/oauth2/v2/userinfo" {
			responseBody, err := json.Marshal(googleUser)
			require.NoError(t, err, "unable to marshal oauth token")
			resp.Header().Set("Content-Type", "application/json")
			resp.Write(responseBody)
			return
		}
		resp.WriteHeader(http.StatusInternalServerError)
	}

	_, shutdown, err := common.StartAPIMockServerCustomPort(common.APIMockServerDefaultPort, http.HandlerFunc(handler))
	defer shutdown()
	require.NoError(t, err, "unable to start OVH api mock server")

	/* Sign state */
	b64state, err := state.SignedString([]byte(ctx.GetConfig().GoogleAPISecret))
	require.NoError(t, err, "unable to sign state")

	req, err := http.NewRequest("GET", "/auth/google/login?code=code&state="+url.QueryEscape(b64state), bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")
	req.AddCookie(&http.Cookie{Name: loginCookieName, Value: b64state})

	req = req.WithContext(gocontext.WithValue(gocontext.TODO(), googleEndpointContextKey, oauth2TestEndpoint))

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	context.TestForbidden(t, rr, "unable to create user from untrusted source IP address")
}

func TestGoogleCallbackExistingUserInvalidDomain(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().GoogleAuthentication = true
	ctx.GetConfig().GoogleAPIClientID = "google_api_client_id"
	ctx.GetConfig().GoogleAPISecret = "google_api_secret"
	ctx.GetConfig().GoogleValidDomains = []string{"allowed.com"}

	/* Generate state */
	state := jwt.New(jwt.SigningMethodHS256)
	state.Claims.(jwt.MapClaims)["redirectURL"] = "https://plik.root.gg/auth/google/callback"
	state.Claims.(jwt.MapClaims)["expire"] = time.Now().Add(time.Minute * 5).Unix()

	oauthToken := struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int32  `json:"expires_in"`
	}{
		AccessToken:  "access_token",
		TokenType:    "token_type",
		RefreshToken: "refresh_token",
		ExpiresIn:    int32(time.Now().Add(5 * time.Minute).Unix()),
	}

	// User email domain does NOT match GoogleValidDomains
	googleUser := api_oauth2.Userinfo{
		Id:    "plik",
		Email: "plik@root.gg",
		Name:  "plik.root.gg",
	}

	// Pre-create user (simulates previously allowed domain)
	user := common.NewUser(common.ProviderGoogle, googleUser.Email)
	user.Login = googleUser.Email
	user.Name = googleUser.Name
	user.Email = googleUser.Email
	err := ctx.GetMetadataBackend().CreateUser(user)
	require.NoError(t, err, "unable to create test user")

	handler := func(resp http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/token" {
			responseBody, err := json.Marshal(oauthToken)
			require.NoError(t, err, "unable to marshal oauth token")
			resp.Header().Set("Content-Type", "application/json")
			resp.Write(responseBody)
			return
		}
		if req.URL.Path == "/oauth2/v2/userinfo" {
			responseBody, err := json.Marshal(googleUser)
			require.NoError(t, err, "unable to marshal oauth token")
			resp.Header().Set("Content-Type", "application/json")
			resp.Write(responseBody)
			return
		}
		resp.WriteHeader(http.StatusInternalServerError)
	}

	_, shutdown, err := common.StartAPIMockServerCustomPort(common.APIMockServerDefaultPort, http.HandlerFunc(handler))
	defer shutdown()
	require.NoError(t, err, "unable to start api mock server")

	/* Sign state */
	b64state, err := state.SignedString([]byte(ctx.GetConfig().GoogleAPISecret))
	require.NoError(t, err, "unable to sign state")

	req, err := http.NewRequest("GET", "/auth/google/login?code=code&state="+url.QueryEscape(b64state), bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")
	req.AddCookie(&http.Cookie{Name: loginCookieName, Value: b64state})

	req = req.WithContext(gocontext.WithValue(gocontext.TODO(), googleEndpointContextKey, oauth2TestEndpoint))

	rr := ctx.NewRecorder(req)
	GoogleCallback(ctx, rr, req)

	context.TestForbidden(t, rr, "unauthorized domain name")
}
