package gcs

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
)

// newFakeBackend returns a backend for an empty bucket, and the requests it receives
func newFakeBackend(t *testing.T) (backend *Backend, requests *[]string) {
	requests = new([]string)
	server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
		*requests = append(*requests, req.Method)
		http.NotFound(resp, req)
	}))
	t.Cleanup(server.Close)
	t.Setenv("STORAGE_EMULATOR_HOST", server.URL)

	backend, err := NewBackend(NewConfig(map[string]any{"Bucket": "plik"}))
	require.NoError(t, err, "unable to create backend")
	return backend, requests
}

func TestAddFileCut(t *testing.T) {
	backend, requests := newFakeBackend(t)

	cut := io.MultiReader(strings.NewReader("half of the fi"), iotest.ErrReader(errors.New("cut")))
	err := backend.AddFile(&common.File{ID: "file", UploadID: "upload"}, cut)
	require.ErrorContains(t, err, "cut")
	require.Empty(t, *requests, "the partial file has been saved")
}

func TestRemoveMissingFile(t *testing.T) {
	backend, _ := newFakeBackend(t)

	err := backend.RemoveFile(&common.File{ID: "file", UploadID: "upload"})
	require.NoError(t, err, "removing a file that is already gone is not an error")
}
