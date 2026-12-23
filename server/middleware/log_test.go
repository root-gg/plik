package middleware

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
)

func TestLog(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	log := ctx.GetLogger()
	ctx.GetConfig().Debug = true

	buffer := &bytes.Buffer{}
	log.SetOutput(buffer)

	req, err := http.NewRequest("GET", "file", bytes.NewBuffer([]byte("request body")))
	require.NoError(t, err, "unable to create new request")

	req.RequestURI = "/me/token/secret?token=secret"
	req = mux.SetURLVars(req, map[string]string{"token": "secret"})

	rr := ctx.NewRecorder(req)
	Log(ctx, common.DummyHandler).ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code, "invalid handler response status code")
	require.Contains(t, string(buffer.Bytes()), "GET /me/token/... [200", "invalid log message")
	require.NotContains(t, string(buffer.Bytes()), "request body", "invalid log message")
	require.NotContains(t, string(buffer.Bytes()), "secret", "token logged")
}

func TestLogDebug(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	log := ctx.GetLogger()
	ctx.GetConfig().DebugRequests = true

	buffer := &bytes.Buffer{}
	log.SetOutput(buffer)

	req, err := http.NewRequest("GET", "/version", bytes.NewBuffer([]byte("request body")))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	Log(ctx, common.DummyHandler).ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code, "invalid handler response status code")
	require.Contains(t, string(buffer.Bytes()), "GET /version HTTP/1.1", "invalid log message")
	require.Contains(t, string(buffer.Bytes()), "request body", "invalid log message")
}

func TestLogDebugNoBody(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	log := ctx.GetLogger()
	ctx.GetConfig().DebugRequests = true

	buffer := &bytes.Buffer{}
	log.SetOutput(buffer)

	req, err := http.NewRequest("POST", "/file", bytes.NewBuffer([]byte("request body")))
	require.NoError(t, err, "unable to create new request")

	req.RequestURI = "/file"

	rr := ctx.NewRecorder(req)
	Log(ctx, common.DummyHandler).ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code, "invalid handler response status code")
	require.Contains(t, string(buffer.Bytes()), "POST /file", "invalid log message")
	require.NotContains(t, string(buffer.Bytes()), "request body", "invalid log message")
}
