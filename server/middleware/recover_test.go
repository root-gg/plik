package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"

	"github.com/root-gg/plik/server/context"
)

func TestPanic(t *testing.T) {
	config := &common.Configuration{}
	setup := func(ctx *context.Context) { ctx.SetConfig(config) }

	handler := func(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
		panic("defuk")
	}

	rr := httptest.NewRecorder()
	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	context.NewChain(Context(setup), Recover).Then(handler).ServeHTTP(rr, req)
	context.TestInternalServerError(t, rr, "internal server error")
}

// A handler panics with http.ErrAbortHandler to cut the connection : net/http must get it
func TestPanicAbortHandler(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	buffer := &bytes.Buffer{}
	ctx.GetLogger().SetOutput(buffer)

	handler := http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		panic(http.ErrAbortHandler)
	})

	req, err := http.NewRequest("GET", "path", nil)
	require.NoError(t, err, "unable to create new request")
	req.RequestURI = "path"

	require.PanicsWithValue(t, http.ErrAbortHandler, func() {
		Log(ctx, Recover(ctx, handler)).ServeHTTP(ctx.NewRecorder(req), req)
	})
	require.Contains(t, buffer.String(), "GET path", "the request must be logged")
}

func TestPanicDebug(t *testing.T) {
	config := &common.Configuration{Debug: true}
	setup := func(ctx *context.Context) { ctx.SetConfig(config) }

	handler := func(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
		panic("defuk")
	}

	rr := httptest.NewRecorder()
	req, err := http.NewRequest("GET", "", &bytes.Buffer{})
	require.NoError(t, err, "unable to create new request")

	context.NewChain(Context(setup), Recover).Then(handler).ServeHTTP(rr, req)
	context.TestInternalServerError(t, rr, "panic : defuk")
}
