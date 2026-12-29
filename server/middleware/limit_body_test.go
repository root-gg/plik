package middleware

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// NeverEndingReader is an io.Reader that never returns io.EOF.
type NeverEndingReader struct{}

func (r *NeverEndingReader) Read(p []byte) (n int, err error) {
	for i := range p {
		p[i] = byte('x')
	}
	return len(p), nil
}

func TestLimitBodyTooBig(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	req, err := http.NewRequest("POST", "/upload", &NeverEndingReader{})
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	LimitBody(ctx, common.DummyHandler).ServeHTTP(rr, req)

	context.TestBadRequest(t, rr, "http: request body too large")
}

// The next middlewares check the rights: they must not run while the client is still sending
func TestLimitBodyReadsFirst(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	body := bytes.NewBufferString(`{"admin":true}`)
	req, err := http.NewRequest("POST", "/user", body)
	require.NoError(t, err, "unable to create new request")

	LimitBody(ctx, http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		require.Zero(t, body.Len(), "the body must be read before")
		content, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.Equal(t, `{"admin":true}`, string(content))
	})).ServeHTTP(ctx.NewRecorder(req), req)
}

func TestLimitBodySkip(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	for _, target := range []string{
		"GET /upload",
		"DELETE /upload/abc123",
		"POST /file/abc123",
		"POST /stream/abc123/file1/test.txt",
		"POST /",
		"PUT /beach.jpg",
	} {
		method, path, _ := strings.Cut(target, " ")
		req, err := http.NewRequest(method, path, &NeverEndingReader{})
		require.NoError(t, err, "unable to create new request")

		handler := LimitBody(ctx, http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
			_, err := io.CopyN(io.Discard, req.Body, 2*maxAPIBodySize)
			require.NoError(t, err, "the body of %s must not be limited", target)
		}))
		handler.ServeHTTP(ctx.NewRecorder(req), req)
	}
}
