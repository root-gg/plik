package plik

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/root-gg/plik/server/context"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
)

func TestCreateUploadInvalidParams(t *testing.T) {
	_, pc := newPlikServerAndClient()

	_, err := pc.create(nil)
	common.RequireError(t, err, "missing upload params")

	pc.URL = string([]byte{0})

	_, err = pc.create(&common.Upload{})
	common.RequireError(t, err, "invalid control character in URL")
}

func TestCreateUploadAPIFail(t *testing.T) {
	_, pc := newPlikServerAndClient()

	_, err := pc.create(&common.Upload{})
	common.RequireError(t, err, "connection refused")

	port, shutdown, err := common.StartAPIMockServer(common.DummyHandler)
	pc.URL = fmt.Sprintf("http://127.0.0.1:%d", port)
	require.NoError(t, err, "unable to start plik server")
	defer shutdown()

	_, err = pc.create(&common.Upload{})
	common.RequireError(t, err, "unexpected end of JSON input")
}

func TestCreateUploadInvalidJSON(t *testing.T) {
	_, pc := newPlikServerAndClient()

	_, err := pc.GetServerVersion()
	common.RequireError(t, err, "connection refused")

	handler := http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		resp.Write([]byte("invalid json"))
	})

	port, shutdown, err := common.StartAPIMockServer(handler)
	pc.URL = fmt.Sprintf("http://127.0.0.1:%d", port)
	defer shutdown()
	require.NoError(t, err, "unable to start HTTP server server")

	_, err = pc.create(&common.Upload{})
	common.RequireError(t, err, "invalid character 'i' looking for beginning of value")
}

func TestUploadFileNoUpload(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	err = common.CheckHTTPServer(ps.GetConfig().ListenPort)
	require.NoError(t, err, "server unreachable")

	upload := &common.Upload{}
	file := upload.NewFile()
	file.Name = "filename"
	upload.InitializeForTests()

	_, err = pc.uploadFile(upload, file, bytes.NewBufferString("data"))
	common.RequireError(t, err, "upload "+upload.ID+" not found")
}

func TestUploadFileReaderError(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	err = common.CheckHTTPServer(ps.GetConfig().ListenPort)
	require.NoError(t, err, "server unreachable")

	upload := &common.Upload{}
	file := upload.NewFile()
	file.Name = "filename"
	upload.InitializeForTests()

	_, err = pc.uploadFile(upload, file, common.NewErrorReaderString("io error"))
	common.RequireError(t, err, "io error")
}

func TestUploadFileInvalidParams(t *testing.T) {
	_, pc := newPlikServerAndClient()

	_, err := pc.uploadFile(nil, nil, nil)
	common.RequireError(t, err, "missing file upload parameter")

	pc.URL = string([]byte{0})

	_, err = pc.uploadFile(&common.Upload{}, common.NewFile(), &bytes.Buffer{})
	common.RequireError(t, err, "invalid control character in URL")
}

func TestUploadFileAPIFail(t *testing.T) {
	_, pc := newPlikServerAndClient()

	_, err := pc.uploadFile(&common.Upload{}, common.NewFile(), &bytes.Buffer{})
	common.RequireError(t, err, "connection refused")

	port, shutdown, err := common.StartAPIMockServer(common.DummyHandler)
	pc.URL = fmt.Sprintf("http://127.0.0.1:%d", port)
	defer shutdown()
	require.NoError(t, err, "unable to start HTTP server server")

	_, err = pc.uploadFile(&common.Upload{}, common.NewFile(), &bytes.Buffer{})
	common.RequireError(t, err, "unexpected end of JSON input")
}

func TestUploadFileInvalidJSON(t *testing.T) {
	_, pc := newPlikServerAndClient()

	_, err := pc.GetServerVersion()
	common.RequireError(t, err, "connection refused")

	handler := http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		resp.Write([]byte("invalid json"))
	})

	port, shutdown, err := common.StartAPIMockServer(handler)
	pc.URL = fmt.Sprintf("http://127.0.0.1:%d", port)
	defer shutdown()
	require.NoError(t, err, "unable to start HTTP server server")

	_, err = pc.uploadFile(&common.Upload{}, common.NewFile(), &bytes.Buffer{})
	common.RequireError(t, err, "invalid character 'i' looking for beginning of value")
}

// The content of the files isn't displayed
func TestMakeRequestDebug(t *testing.T) {
	for _, test := range []struct {
		method       string
		path         string
		showRequest  bool
		showResponse bool
	}{
		{"GET", "/", true, true},
		{"POST", "/file", false, true},
		{"POST", "/stream", false, true},
		{"GET", "/file", true, false},
		{"GET", "/archive", true, false},
	} {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			_, pc := newPlikServerAndClient()
			pc.Debug = true

			port, shutdown, err := common.StartAPIMockServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
				resp.Write([]byte("display this response"))
			}))
			require.NoError(t, err, "unable to start HTTP server server")
			defer shutdown()

			req, err := http.NewRequest(test.method, fmt.Sprintf("http://127.0.0.1:%d%s", port, test.path), bytes.NewBufferString("display this request"))
			require.NoError(t, err, "unable to create request")

			// Temporarily hijack stderr
			reader, writer, err := os.Pipe()
			require.NoError(t, err)
			stderr := os.Stderr
			os.Stderr = writer
			_, err = pc.makeRequest(req)
			os.Stderr = stderr
			require.NoError(t, err)
			require.NoError(t, writer.Close())

			output, err := io.ReadAll(reader)
			require.NoError(t, err, "unable to read output")
			require.Contains(t, string(output), "X-Clientapp")
			require.Contains(t, string(output), "X-Clientversion")
			require.Equal(t, test.showRequest, strings.Contains(string(output), "display this request"), "request displayed")
			require.Equal(t, test.showResponse, strings.Contains(string(output), "display this response"), "response displayed")
		})
	}
}

func TestMakeRequestErrorParsing(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	handler := http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		ctx := &context.Context{}
		ctx.SetReq(req)
		ctx.SetResp(resp)
		ctx.BadRequest("plik_api_error")
	})

	port, shutdown, err := common.StartAPIMockServer(handler)
	pc.URL = fmt.Sprintf("http://127.0.0.1:%d", port)
	defer shutdown()
	require.NoError(t, err, "unable to start HTTP server server")

	req, err := http.NewRequest("GET", pc.URL+"/", nil)
	require.NoError(t, err, "unable to create request")

	_, err = pc.makeRequest(req)
	common.RequireError(t, err, "400 Bad Request : plik_api_error")
}

func TestMakeRequestErrorParsingInvalidJSON(t *testing.T) {
	_, pc := newPlikServerAndClient()

	handler := http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		resp.WriteHeader(http.StatusInternalServerError)
		resp.Write([]byte("plik_api_error"))
	})

	port, shutdown, err := common.StartAPIMockServer(handler)
	pc.URL = fmt.Sprintf("http://127.0.0.1:%d", port)
	defer shutdown()
	require.NoError(t, err, "unable to start HTTP server server")

	req, err := http.NewRequest("GET", pc.URL+"/", nil)
	require.NoError(t, err, "unable to create request")

	_, err = pc.makeRequest(req)
	common.RequireError(t, err, "500 Internal Server Error : plik_api_error")
}

func TestMakeRequestErrorParsingEmpty(t *testing.T) {
	_, pc := newPlikServerAndClient()

	handler := http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		resp.WriteHeader(http.StatusInternalServerError)
	})

	port, shutdown, err := common.StartAPIMockServer(handler)
	pc.URL = fmt.Sprintf("http://127.0.0.1:%d", port)
	defer shutdown()
	require.NoError(t, err, "unable to start HTTP server server")

	req, err := http.NewRequest("GET", pc.URL+"/", nil)
	require.NoError(t, err, "unable to create request")

	_, err = pc.makeRequest(req)
	common.RequireError(t, err, "500 Internal Server Error")
}
