package handlers

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/root-gg/utils"
	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

func TestLocalLogin(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
	ctx.GetConfig().LocalAuthentication = true

	user := common.NewUser(common.ProviderLocal, "user")
	user.Name = "user"
	user.Login = "user"
	user.Password, _ = common.HashPassword("password")
	err := ctx.GetMetadataBackend().CreateUser(user)
	require.NoError(t, err, "create user error")

	credentials, _ := utils.ToJson(struct{ Login, Password string }{"user", "password"})
	req, err := http.NewRequest("GET", "/auth/local/login", bytes.NewBuffer(credentials))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	LocalLogin(ctx, rr, req)

	context.TestOK(t, rr)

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
}

func TestLocalLoginRefused(t *testing.T) {
	password, err := common.HashPassword("password")
	require.NoError(t, err)

	for _, test := range []struct {
		name     string
		disabled bool
		site     string // Sec-Fetch-Site header
		body     string
		status   int
		message  string
	}{
		{name: "from another site", site: "cross-site", body: `{"login":"user","password":"password"}`, status: http.StatusForbidden, message: "login refused, it comes from another site"},
		{name: "disabled", disabled: true, body: `{"login":"user","password":"password"}`, status: http.StatusBadRequest, message: "local authentication is disabled"},
		{name: "invalid JSON", body: "blah", status: http.StatusBadRequest, message: "unable to deserialize request body"},
		{name: "missing login", body: `{"password":"password"}`, status: http.StatusBadRequest, message: "missing login"},
		{name: "missing password", body: `{"login":"user"}`, status: http.StatusBadRequest, message: "missing password"},
		{name: "unknown user", body: `{"login":"nobody","password":"password"}`, status: http.StatusForbidden, message: "invalid credentials"},
		{name: "wrong password", body: `{"login":"user","password":"invalid"}`, status: http.StatusForbidden, message: "invalid credentials"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := newTestingContext(common.NewConfiguration())
			ctx.GetConfig().FeatureAuthentication = common.FeatureEnabled
			ctx.GetConfig().LocalAuthentication = !test.disabled

			user := common.NewUser(common.ProviderLocal, "user")
			user.Password = password
			err := ctx.GetMetadataBackend().CreateUser(user)
			require.NoError(t, err, "create user error")

			req, err := http.NewRequest("POST", "/auth/local/login", bytes.NewBufferString(test.body))
			require.NoError(t, err, "unable to create new request")
			req.Header.Set("Sec-Fetch-Site", test.site)

			rr := ctx.NewRecorder(req)
			LocalLogin(ctx, rr, req)

			context.TestFail(t, rr, test.status, test.message)
			require.Empty(t, rr.Result().Cookies(), "a refused login must not open a session")
		})
	}
}
