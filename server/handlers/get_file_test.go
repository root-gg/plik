package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
	data_test "github.com/root-gg/plik/server/data/testing"
)

func createTestFile(ctx *context.Context, file *common.File, reader io.Reader) (err error) {
	dataBackend := ctx.GetDataBackend()
	err = dataBackend.AddFile(file, reader)
	return err
}

func TestGetFile(t *testing.T) {
	config := common.NewConfiguration()
	ctx := newTestingContext(config)

	data := "data"

	upload := &common.Upload{IsAdmin: true}
	file := upload.NewFile()
	file.Name = "file"
	file.Status = common.FileUploaded
	file.Md5 = "12345"
	file.Type = "type"
	file.Size = int64(len(data))
	createTestUpload(t, ctx, upload)

	err := createTestFile(ctx, file, bytes.NewBuffer([]byte(data)))
	require.NoError(t, err, "unable to create test file")

	ctx.SetUpload(upload)
	ctx.SetFile(file)

	req, err := http.NewRequest("GET", "/file/"+upload.ID+"/"+file.ID+"/"+file.Name+"?dl=true", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GetFile(ctx, rr, req)
	context.TestOK(t, rr)

	require.Equal(t, file.Type, rr.Header().Get("Content-Type"), "invalid response content type")
	require.Equal(t, strconv.Itoa(int(file.Size)), rr.Header().Get("Content-Length"), "invalid response content length")

	respBody, err := io.ReadAll(rr.Body)
	require.NoError(t, err, "unable to read response body")

	require.Equal(t, data, string(respBody), "invalid file content")
	require.NotEmpty(t, rr.Header().Get("X-Content-Type-Options"))
	require.NotEmpty(t, rr.Header().Get("X-Frame-Options"))
	require.NotEmpty(t, rr.Header().Get("Content-Security-Policy"))
	require.Equal(t, rr.Header().Get("Content-Disposition"), fmt.Sprintf(`attachment; filename="%s"`, file.Name))
}

func TestGetOneShotFile(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	upload := &common.Upload{}
	upload.InitializeForTests()
	upload.OneShot = true
	file := upload.NewFile()
	file.Name = "file"
	file.Status = "uploaded"
	createTestUpload(t, ctx, upload)

	data := "data"
	err := createTestFile(ctx, file, bytes.NewBuffer([]byte(data)))
	require.NoError(t, err, "unable to create test file")

	ctx.SetUpload(upload)
	ctx.SetFile(file)

	req, err := http.NewRequest("GET", "/file/"+upload.ID+"/"+file.ID+"/"+file.Name, bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GetFile(ctx, rr, req)

	context.TestOK(t, rr)

	respBody, err := io.ReadAll(rr.Body)
	require.NoError(t, err, "unable to read response body")
	require.Equal(t, data, string(respBody), "invalid file content")

	require.NotEmpty(t, rr.Header().Get("Cache-Control"))
	require.NotEmpty(t, rr.Header().Get("Pragma"))
	require.NotEmpty(t, rr.Header().Get("Expires"))

	f, err := ctx.GetMetadataBackend().GetFile(file.ID)
	require.NoError(t, err, "unable to get file metadata")
	require.Equal(t, common.FileDeleted, f.Status, "invalid file status")
	require.Equal(t, int64(1), f.Downloads, "invalid file downloads")
}

func TestGetProcessingFile(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())

	upload := common.NewUpload()
	upload.OneShot = true
	file := upload.NewFile()
	file.Name = "file"
	file.Status = common.FileProcessing
	createTestUpload(t, ctx, upload)
	require.NoError(t, createTestFile(ctx, file, bytes.NewBufferString("data")))
	ctx.SetUpload(upload)
	ctx.SetFile(file)

	get := func() *httptest.ResponseRecorder {
		req, err := http.NewRequest("GET", "/file/"+upload.ID+"/"+file.ID+"/"+file.Name, nil)
		require.NoError(t, err)
		rr := ctx.NewRecorder(req)
		GetFile(ctx, rr, req)
		return rr
	}
	context.TestNotFound(t, get(), "is not available : processing")

	// The webhook has the upload token. To read the file doesn't count, nor delete it.
	upload.IsAdmin = true
	rr := get()
	context.TestOK(t, rr)
	require.Equal(t, "data", rr.Body.String())

	file, err := ctx.GetMetadataBackend().GetFile(file.ID)
	require.NoError(t, err)
	require.Equal(t, common.FileProcessing, file.Status)
	require.Zero(t, file.Downloads)
}

func TestGetOneShotFileDataBackendError(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	backend := ctx.GetDataBackend().(*data_test.Backend)

	upload := &common.Upload{OneShot: true}
	file := upload.NewFile()
	file.Name = "file"
	file.Status = common.FileUploaded
	createTestUpload(t, ctx, upload)

	err := createTestFile(ctx, file, bytes.NewBufferString("data"))
	require.NoError(t, err, "unable to create test file")

	req, err := http.NewRequest("GET", "/file/"+upload.ID+"/"+file.ID+"/"+file.Name, nil)
	require.NoError(t, err, "unable to create new request")

	backend.SetError(errors.New("data backend error"))
	rr := ctx.NewRecorder(req)
	GetFile(ctx, rr, req)
	context.TestInternalServerError(t, rr, "unable to get file from data backend : data backend error")

	// The file has not been sent : it can still be downloaded
	backend.SetError(nil)
	rr = ctx.NewRecorder(req)
	GetFile(ctx, rr, req)
	context.TestOK(t, rr)
	require.Equal(t, "data", rr.Body.String(), "invalid file content")
}

// cutBackend is a data backend that fails in the middle of a file
type cutBackend struct {
	*data_test.Backend
}

type cutReader struct {
	io.ReadSeekCloser
	reader io.Reader
}

func (r *cutReader) Read(p []byte) (int, error) {
	return r.reader.Read(p)
}

func (b *cutBackend) GetFile(file *common.File) (io.ReadSeekCloser, error) {
	reader, err := b.Backend.GetFile(file)
	return &cutReader{reader, io.MultiReader(io.LimitReader(reader, 2), common.NewErrorReaderString("cut"))}, err
}

func TestGetFileCut(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	backend := &cutBackend{data_test.NewBackend()}
	ctx.SetDataBackend(backend)

	upload := &common.Upload{OneShot: true}
	file := upload.NewFile()
	file.Name = "file"
	file.Status = common.FileUploaded
	createTestUpload(t, ctx, upload)

	err := createTestFile(ctx, file, bytes.NewBufferString("data"))
	require.NoError(t, err, "unable to create test file")

	req, err := http.NewRequest("GET", "/file/"+upload.ID+"/"+file.ID+"/"+file.Name, nil)
	require.NoError(t, err, "unable to create new request")

	require.PanicsWithValue(t, http.ErrAbortHandler, func() {
		GetFile(ctx, ctx.NewRecorder(req), req)
	}, "the connection must be cut")
	require.Empty(t, backend.GetFiles(), "a one-shot file must be removed even if its download is cut")
}

func TestGetStreamingFile(t *testing.T) {
	ctx := newTestingContext(common.NewConfiguration())
	backend := data_test.NewBackend()
	ctx.SetDataBackend(backend)
	ctx.SetStreamBackend(backend)

	upload := &common.Upload{Stream: true}
	upload.InitializeForTests()
	file := upload.NewFile()
	file.Name = "file"
	file.Status = common.FileUploading
	createTestUpload(t, ctx, upload)

	data := "data"
	err := createTestFile(ctx, file, bytes.NewBuffer([]byte(data)))
	require.NoError(t, err, "unable to create test file")

	ctx.SetUpload(upload)
	ctx.SetFile(file)

	req, err := http.NewRequest("GET", "/file/"+upload.ID+"/"+file.ID+"/"+file.Name, bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GetFile(ctx, rr, req)

	context.TestOK(t, rr)

	respBody, err := io.ReadAll(rr.Body)
	require.NoError(t, err, "unable to read response body")
	require.Equal(t, data, string(respBody), "invalid file content")

	require.NotEmpty(t, rr.Header().Get("Cache-Control"))
	require.NotEmpty(t, rr.Header().Get("Pragma"))
	require.NotEmpty(t, rr.Header().Get("Expires"))
}

func TestGetFileNotAvailable(t *testing.T) {
	for _, test := range []struct {
		status string
		stream bool
	}{
		{common.FileMissing, false},
		{common.FileRemoved, false},
		{common.FileDeleted, false},
		{common.FileMissing, true},
	} {
		t.Run(fmt.Sprintf("%s, stream %t", test.status, test.stream), func(t *testing.T) {
			ctx := newTestingContext(common.NewConfiguration())

			upload := &common.Upload{Stream: test.stream}
			upload.InitializeForTests()
			file := upload.NewFile()
			file.Name = "file"
			file.Status = test.status
			err := createTestFile(ctx, file, bytes.NewBufferString("data"))
			require.NoError(t, err, "unable to create test file")
			ctx.SetUpload(upload)
			ctx.SetFile(file)

			req, err := http.NewRequest("GET", "/file/", nil)
			require.NoError(t, err, "unable to create new request")
			rr := ctx.NewRecorder(req)
			GetFile(ctx, rr, req)

			context.TestNotFound(t, rr, fmt.Sprintf("file file (%s) is not available : %s", file.ID, test.status))
		})
	}
}

func TestGetFileInvalidDownloadDomain(t *testing.T) {
	config := common.NewConfiguration()
	ctx := newTestingContext(config)
	config.DownloadDomain = "http://download.domain"

	err := config.Initialize()
	require.NoError(t, err, "Unable to initialize config")

	req, err := http.NewRequest("GET", "/file/", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")
	req.Host = "invalid.domain"

	rr := ctx.NewRecorder(req)
	GetFile(ctx, rr, req)
	context.TestBadRequest(t, rr, "Invalid download domain invalid.domain")
}

func TestGetFileMissingUpload(t *testing.T) {
	config := common.NewConfiguration()
	ctx := newTestingContext(config)

	req, err := http.NewRequest("GET", "/file/", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	require.PanicsWithValue(t, "missing upload from context", func() {
		GetFile(ctx, rr, req)
	})
}

func TestGetFileMissingFile(t *testing.T) {
	config := common.NewConfiguration()
	ctx := newTestingContext(config)
	ctx.SetUpload(&common.Upload{})

	req, err := http.NewRequest("GET", "/file/", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	require.PanicsWithValue(t, "missing file from context", func() {
		GetFile(ctx, rr, req)
	})
}

// A browser must not run what is in the file
func TestGetFileUnsafeType(t *testing.T) {
	for _, fileType := range []string{"html", "image/svg+xml", "text/xml", "application/javascript", "application/x-shockwave-flash", "application/pdf", ""} {
		t.Run(strconv.Quote(fileType), func(t *testing.T) {
			ctx := newTestingContext(common.NewConfiguration())

			upload := &common.Upload{}
			upload.InitializeForTests()
			file := upload.NewFile()
			file.Type = fileType
			file.Status = common.FileUploaded
			err := createTestFile(ctx, file, bytes.NewBufferString("data"))
			require.NoError(t, err, "unable to create test file")
			ctx.SetUpload(upload)
			ctx.SetFile(file)

			req, err := http.NewRequest("GET", "/file/", nil)
			require.NoError(t, err, "unable to create new request")
			rr := ctx.NewRecorder(req)
			GetFile(ctx, rr, req)

			context.TestOK(t, rr)
			require.Equal(t, "application/octet-stream", rr.Header().Get("Content-Type"))
		})
	}
}

func TestGetFileDataBackendError(t *testing.T) {
	config := common.NewConfiguration()
	ctx := newTestingContext(config)

	upload := &common.Upload{}
	upload.InitializeForTests()

	file := upload.NewFile()
	file.Name = "file"
	file.Status = common.FileUploaded
	err := createTestFile(ctx, file, bytes.NewBuffer([]byte("data")))
	require.NoError(t, err, "unable to create test file")

	ctx.SetUpload(upload)
	ctx.SetFile(file)

	ctx.GetDataBackend().(*data_test.Backend).SetError(errors.New("data backend error"))
	req, err := http.NewRequest("GET", "/file/", bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GetFile(ctx, rr, req)
	context.TestInternalServerError(t, rr, "unable to get file from data backend : data backend error")
}

func TestGetFileE2EERedirectBrowser(t *testing.T) {
	config := common.NewConfiguration()
	config.Path = "/sub"
	ctx := newTestingContext(config)

	upload := &common.Upload{E2EE: "age"}
	upload.InitializeForTests()
	file := upload.NewFile()
	file.Name = "file"
	file.Status = common.FileUploaded
	createTestUpload(t, ctx, upload)

	err := createTestFile(ctx, file, bytes.NewBuffer([]byte("encrypted")))
	require.NoError(t, err, "unable to create test file")

	ctx.SetUpload(upload)
	ctx.SetFile(file)

	req, err := http.NewRequest("GET", "/file/"+upload.ID+"/"+file.ID+"/"+file.Name, bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")

	rr := ctx.NewRecorder(req)
	GetFile(ctx, rr, req)

	require.Equal(t, http.StatusTemporaryRedirect, rr.Code, "expected redirect for a browser")
	require.Equal(t, "/sub/#/?id="+upload.ID, rr.Header().Get("Location"), "E2EE redirect should include the configured Path prefix")
}

func TestGetFileE2EEContentType(t *testing.T) {
	config := common.NewConfiguration()
	ctx := newTestingContext(config)

	upload := &common.Upload{E2EE: "age"}
	upload.InitializeForTests()
	file := upload.NewFile()
	file.Name = "photo.png"
	file.Type = "image/png"
	file.Status = common.FileUploaded
	createTestUpload(t, ctx, upload)

	err := createTestFile(ctx, file, bytes.NewBuffer([]byte("encrypted")))
	require.NoError(t, err, "unable to create test file")

	ctx.SetUpload(upload)
	ctx.SetFile(file)

	// Non-browser request (e.g. curl) — should get raw bytes with octet-stream
	req, err := http.NewRequest("GET", "/file/"+upload.ID+"/"+file.ID+"/"+file.Name, bytes.NewBuffer([]byte{}))
	require.NoError(t, err, "unable to create new request")

	rr := ctx.NewRecorder(req)
	GetFile(ctx, rr, req)
	context.TestOK(t, rr)

	require.Equal(t, "application/octet-stream", rr.Header().Get("Content-Type"), "E2EE files should be served as octet-stream")

	respBody, err := io.ReadAll(rr.Body)
	require.NoError(t, err, "unable to read response body")
	require.Equal(t, "encrypted", string(respBody), "should receive raw encrypted bytes")
}
