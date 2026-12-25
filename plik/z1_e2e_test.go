package plik

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/server"
)

func TestUploadFileTwice(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload := &common.Upload{}
	uploadParams, err := pc.create(upload)
	require.NoError(t, err, "unable to create upload")
	require.NotNil(t, uploadParams, "invalid nil uploads params")
	require.NotZero(t, uploadParams.ID, "invalid upload id")

	file := &common.File{}
	file.Name = "filename"

	fileParams, err := pc.uploadFile(uploadParams, file, bytes.NewBufferString("data"))
	require.NoError(t, err, "unable to upload file")
	require.NotNil(t, fileParams, "invalid nil file params")
	require.NotZero(t, fileParams.ID, "invalid file id")

	_, err = pc.uploadFile(uploadParams, fileParams, bytes.NewBufferString("data"))
	require.Error(t, err, "missing error")
	require.Contains(t, err.Error(), "invalid file status uploaded, expected missing", "invalid error")
}

func TestDownloadDuringUpload(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload := pc.NewUpload()
	upload.OneShot = true

	data := "data data data"
	lockedReader := NewLockedReader(bytes.NewBufferString(data))
	file := upload.AddFileFromReader("filename", lockedReader)

	err = upload.Create()
	require.NoError(t, err, "unable to create upload")
	require.True(t, upload.Metadata().OneShot, "invalid upload non oneshot")

	// The file has not been uploaded
	_, err = pc.downloadFile(upload.Metadata(), file.Metadata())
	require.Error(t, err, "unable to download file")
	require.Contains(t, err.Error(), fmt.Sprintf("file %s (%s) is not available : missing", file.Name, file.metadata.ID), "invalid error")

	var wg sync.WaitGroup
	wg.Go(func() {
		err = upload.Upload()
		require.NoError(t, err, "unable to upload file")
	})

	time.Sleep(time.Second)

	// The file is being uploaded
	_, err = pc.downloadFile(upload.Metadata(), file.Metadata())
	require.Error(t, err, "unable to download file")
	require.Contains(t, err.Error(), fmt.Sprintf("file %s (%s) is not available : uploading", file.Name, file.metadata.ID), "invalid error")

	lockedReader.Unleash()
	wg.Wait()

	// The file has been uploaded
	reader, err := pc.downloadFile(upload.Metadata(), file.Metadata())
	require.NoError(t, err, "unable to download file")
	content, err := io.ReadAll(reader)
	require.NoError(t, err, "unable to read file")
	require.Equal(t, data, string(content), "invalid file content")
}

func TestOneShot(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	pc.OneShot = true

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	data := "data data data"
	upload, file, err := pc.UploadReader("filename", bytes.NewBufferString(data))
	require.NoError(t, err, "unable to upload file")

	require.True(t, upload.Metadata().OneShot, "invalid upload non oneshot")

	reader, err := pc.downloadFile(upload.Metadata(), file.Metadata())
	require.NoError(t, err, "unable to download file")
	content, err := io.ReadAll(reader)
	require.NoError(t, err, "unable to read file")
	require.Equal(t, data, string(content), "invalid file content")

	_, err = pc.downloadFile(upload.Metadata(), file.Metadata())
	require.Error(t, err, "unable to download file")
	require.Contains(t, err.Error(), fmt.Sprintf("file %s (%s) is not available : deleted", file.Name, file.metadata.ID), "invalid error")
}

func TestDownloadOneShotBeforeUpload(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload := pc.NewUpload()
	upload.OneShot = true

	data := "data data data"
	file := upload.AddFileFromReader("filename", bytes.NewBufferString(data))

	err = upload.Create()
	require.NoError(t, err, "unable to create upload")
	require.True(t, upload.Metadata().OneShot, "invalid upload non oneshot")

	// This should not trigger a file status change and make it impossible to download the file afterwards
	_, err = pc.downloadFile(upload.Metadata(), file.Metadata())
	require.Error(t, err, "unable to download file")
	require.Contains(t, err.Error(), fmt.Sprintf("file %s (%s) is not available : missing", file.Name, file.metadata.ID), "invalid error")

	err = upload.Upload()
	require.NoError(t, err, "unable to upload file")

	reader, err := pc.downloadFile(upload.Metadata(), file.Metadata())
	require.NoError(t, err, "unable to download file")
	content, err := io.ReadAll(reader)
	require.NoError(t, err, "unable to read file")
	require.Equal(t, data, string(content), "invalid file content")

	_, err = pc.downloadFile(upload.Metadata(), file.Metadata())
	require.Error(t, err, "unable to download file")
	require.Contains(t, err.Error(), fmt.Sprintf("file %s (%s) is not available : deleted", file.Name, file.metadata.ID), "invalid error")
}

func TestRemoveFileWithoutUploadToken(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	data := "data data data"
	upload, file, err := pc.UploadReader("filename", bytes.NewBufferString(data))
	require.NoError(t, err, "unable to upload file")
	require.Len(t, upload.Files(), 1, "invalid file count")

	upload.Metadata().UploadToken = ""
	err = pc.removeFile(upload.Metadata(), file.Metadata())
	require.Error(t, err, "unable to remove file")
	require.Contains(t, err.Error(), "you are not allowed to remove files from this upload", "invalid error")
}

func TestRemovable(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	pc.Removable = true

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	data := "data data data"
	upload, file, err := pc.UploadReader("filename", bytes.NewBufferString(data))
	require.NoError(t, err, "unable to upload file")
	require.Len(t, upload.Files(), 1, "invalid file count")

	upload.Metadata().UploadToken = ""
	err = pc.removeFile(upload.Metadata(), file.Metadata())
	require.NoError(t, err, "unable to upload file")
}

func TestUploadWithoutUploadToken(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload := pc.NewUpload()
	file := upload.AddFileFromReader("filename", bytes.NewBufferString("data"))

	err = upload.Create()
	require.NoError(t, err, "unable to create upload")
	require.NotNil(t, upload.Metadata(), "upload has not been created")
	require.NotZero(t, upload.ID(), "invalid upload id")

	upload.Metadata().UploadToken = ""
	err = file.Upload()
	require.Error(t, err, "should not be able to upload file to anonymous upload")
	require.Contains(t, err.Error(), "you are not allowed to add file to this upload", "invalid error")
}

func TestStream(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	pc.Stream = true

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	data := "data data data"

	upload := pc.NewUpload()
	file := upload.AddFileFromReader("filename", bytes.NewBufferString(data))

	err = upload.Create()
	require.NoError(t, err, "unable to create upload")
	require.True(t, upload.Stream, "invalid nil error params")

	errors := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Go(func() {
		time.Sleep(50 * time.Millisecond)
		errors <- upload.Upload()
	})

	f := func() {
		for {
			time.Sleep(20 * time.Millisecond)
			reader, err := pc.downloadFile(upload.Metadata(), file.Metadata())
			if err != nil {
				continue
			}
			content, err := io.ReadAll(reader)
			require.NoError(t, err, "unable to read file")
			require.Equal(t, data, string(content), "invalid file content")
			break
		}
		wg.Wait()
	}

	err = common.TestTimeout(f, time.Second)
	require.NoError(t, err, "timeout")

	err = <-errors
	require.NoError(t, err, "upload error")

	time.Sleep(time.Second)

	_, err = pc.downloadFile(upload.Metadata(), file.Metadata())
	require.Error(t, err, "unable to download file")
	require.Contains(t, err.Error(), fmt.Sprintf("file %s (%s) is not available : deleted", file.Name, file.metadata.ID), "invalid error")
}

// startStream create a stream upload and start to send its file
func startStream(t *testing.T, ps *server.PlikServer, pc *Client, oneShot bool, reader io.Reader) (upload *Upload, file *File, uploadErr chan error) {
	upload = pc.NewUpload()
	upload.Stream = true
	upload.OneShot = oneShot
	file = upload.AddFileFromReader("filename", reader)
	require.NoError(t, upload.Create(), "unable to create upload")

	uploadErr = make(chan error, 1)
	go func() { uploadErr <- upload.Upload() }()
	requireFileStatus(t, ps, file, common.FileUploading)

	return upload, file, uploadErr
}

func requireFileStatus(t *testing.T, ps *server.PlikServer, file *File, status string) {
	require.Eventually(t, func() bool {
		f, err := ps.GetMetadataBackend().GetFile(file.Metadata().ID)
		return err == nil && f != nil && f.Status == status
	}, 5*time.Second, 10*time.Millisecond, "file status is not %s", status)
}

func downloadStream(t *testing.T, pc *Client, upload *Upload, file *File) (content []byte, err error) {
	var reader io.ReadCloser
	require.Eventually(t, func() bool {
		reader, err = pc.downloadFile(upload.Metadata(), file.Metadata())
		return err == nil
	}, 5*time.Second, 10*time.Millisecond, "unable to download file")
	defer reader.Close()
	return io.ReadAll(reader)
}

func TestStreamOneShot(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)
	require.NoError(t, startWithClient(ps, pc), "unable to start plik server")

	upload, file, uploadErr := startStream(t, ps, pc, true, bytes.NewBufferString("data"))

	content, err := downloadStream(t, pc, upload, file)
	require.NoError(t, err, "unable to read file")
	require.Equal(t, "data", string(content), "invalid file content")
	require.NoError(t, <-uploadErr, "upload error")
	requireFileStatus(t, ps, file, common.FileDeleted)
}

func TestStreamCut(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)
	require.NoError(t, startWithClient(ps, pc), "unable to start plik server")

	data := bytes.NewReader(make([]byte, 100000))
	upload, file, uploadErr := startStream(t, ps, pc, false, io.MultiReader(data, common.NewErrorReaderString("cut")))

	_, err := downloadStream(t, pc, upload, file)
	require.Error(t, err, "the file looks complete to the downloader")
	require.Error(t, <-uploadErr, "missing upload error")
	requireFileStatus(t, ps, file, common.FileMissing) // Can be retried
}

func TestStreamCancel(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)
	require.NoError(t, startWithClient(ps, pc), "unable to start plik server")

	_, file, uploadErr := startStream(t, ps, pc, false, bytes.NewBufferString("data"))
	time.Sleep(50 * time.Millisecond)
	require.NoError(t, file.Delete(), "unable to remove file")

	select {
	case err := <-uploadErr:
		require.Error(t, err, "missing upload error")
	case <-time.After(5 * time.Second):
		require.Fail(t, "the upload still waits for a download")
	}
}

func TestTTL(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload := pc.NewUpload()
	upload.TTL = 1
	err = upload.Create()
	require.NoError(t, err, "unable to upload file")
	require.NotNil(t, upload.Metadata(), "upload has not been created")

	time.Sleep(2 * time.Second)

	_, err = pc.GetUpload(upload.ID())
	require.Error(t, err, "unable to get upload")
	require.Contains(t, err.Error(), "has expired", "upload has not been created")
}

func TestQuickUpload(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	ps.GetConfig().DownloadDomain = fmt.Sprintf("http://127.0.0.1:%d", ps.GetConfig().ListenPort)

	defer shutdown(ps)
	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	content := "data data data"

	var buf bytes.Buffer
	multipartWriter := multipart.NewWriter(&buf)
	writer, err := multipartWriter.CreateFormFile("file", "filename")
	require.NoError(t, err, "create multipart form file error : %s", err)

	_, err = io.Copy(writer, bytes.NewBufferString(content))
	require.NoError(t, err, "io copy error : %s", err)

	err = multipartWriter.Close()
	require.NoError(t, err, "multipart writer close error : %s", err)

	req, err := http.NewRequest("POST", pc.URL, &buf)
	require.NoError(t, err, "unable to create plik request")

	req.Header.Set("Content-Type", multipartWriter.FormDataContentType())

	resp, err := pc.makeRequest(req)
	require.NoError(t, err, "unable to make quick request (%s) %s", req.Method, req.URL.String())
	require.Equal(t, 200, resp.StatusCode, "invalid HTTP response status %s", resp.Status)

	defer func() { _ = resp.Body.Close() }()
	respBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err, "unable to read response body")

	u, err := url.Parse(strings.TrimSpace(string(respBody)))
	require.NoError(t, err, "unable to parse url from response body")

	req, err = http.NewRequest("GET", u.String(), nil)
	require.NoError(t, err, "unable to create new request")
	resp, err = pc.makeRequest(req)
	require.NoError(t, err, "unable to make quick request (%s) %s : %s", req.Method, req.URL.String())
	require.Equal(t, 200, resp.StatusCode, "invalid HTTP response status %s", resp.Status)

	defer func() { _ = resp.Body.Close() }()
	respBody, err = io.ReadAll(resp.Body)
	require.NoError(t, err, "unable to read response body")

	require.Equal(t, content, string(respBody), "invalid file content")
}

func TestCreateUploadWithForbidenOptions(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	uploadToCreate := &common.Upload{}
	uploadToCreate.IsAdmin = true
	uploadToCreate.DownloadDomain = "hack.me"
	uploadToCreate.RemoteIP = "1.3.3.7"
	uploadToCreate.UploadToken = "my-own-token"
	uploadToCreate.CreatedAt = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	uploadParams, err := pc.create(uploadToCreate)
	require.NoError(t, err, "unable to create upload")
	require.NotNil(t, uploadParams, "invalid nil uploads params")
	require.NotZero(t, uploadParams.ID, "invalid upload id")

	upload, err := pc.getUploadWithParams(&common.Upload{ID: uploadParams.ID})
	require.False(t, upload.Metadata().IsAdmin, "invalid upload admin status")
	require.Equal(t, "", upload.Metadata().DownloadDomain, "invalid upload download domain")
	require.Equal(t, "", upload.Metadata().RemoteIP, "invalid upload download domain")
	require.NotEqual(t, uploadToCreate.UploadToken, upload.Metadata().UploadToken, "invalid upload download domain")
	require.NotEqual(t, uploadToCreate.CreatedAt, upload.Metadata().CreatedAt, "invalid upload download domain")
}

func TestUploadFileWithSpecialChars(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	// Filename with #, parentheses, and spaces — all problematic for URLs
	fileName := "#671488 (monitoring-configuration_grafana-dashboards).txt"
	data := "test data with special filename"

	upload, file, err := pc.UploadReader(fileName, bytes.NewBufferString(data))
	require.NoError(t, err, "unable to upload file with special characters in name")
	require.Equal(t, fileName, file.Name, "file name should be preserved")

	// Download the file and verify content
	reader, err := pc.downloadFile(upload.Metadata(), file.Metadata())
	require.NoError(t, err, "unable to download file with special characters in name")
	content, err := io.ReadAll(reader)
	require.NoError(t, err, "unable to read file content")
	require.Equal(t, data, string(content), "file content mismatch")

	// Verify the URL is properly encoded
	fileURL, err := file.GetURL()
	require.NoError(t, err, "unable to get file URL")
	require.Contains(t, fileURL.String(), "%23", "# should be percent-encoded in URL")
	require.NotContains(t, fileURL.String(), "#671488", "raw # should not appear in URL path")

	// Remove should also work
	err = pc.removeFile(upload.Metadata(), file.Metadata())
	require.NoError(t, err, "unable to remove file with special characters in name")
}

// curl --upload-file sends the file as the body of a PUT request
func TestQuickUploadPut(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)
	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	content := "data data data"
	req, err := http.NewRequest("PUT", pc.URL+"/%23my%20file.txt", strings.NewReader(content))
	require.NoError(t, err, "unable to create request")

	resp, err := pc.makeRequest(req)
	require.NoError(t, err, "unable to upload file")
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, 200, resp.StatusCode, "invalid HTTP response status %s", resp.Status)

	fileURL, err := io.ReadAll(resp.Body)
	require.NoError(t, err, "unable to read response body")
	require.Contains(t, string(fileURL), "/%23my%20file.txt", "invalid file name")

	req, err = http.NewRequest("GET", strings.TrimSpace(string(fileURL)), nil)
	require.NoError(t, err, "unable to create request")

	resp, err = pc.makeRequest(req)
	require.NoError(t, err, "unable to download file")
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err, "unable to read response body")
	require.Equal(t, content, string(body), "invalid file content")
}

func TestQuickUploadWithSpecialChars(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	ps.GetConfig().DownloadDomain = fmt.Sprintf("http://127.0.0.1:%d", ps.GetConfig().ListenPort)

	defer shutdown(ps)
	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	fileName := "#test (special).txt"
	content := "test data"

	var buf bytes.Buffer
	multipartWriter := multipart.NewWriter(&buf)
	writer, err := multipartWriter.CreateFormFile("file", fileName)
	require.NoError(t, err, "create multipart form file error : %s", err)

	_, err = io.Copy(writer, bytes.NewBufferString(content))
	require.NoError(t, err, "io copy error : %s", err)

	err = multipartWriter.Close()
	require.NoError(t, err, "multipart writer close error : %s", err)

	req, err := http.NewRequest("POST", pc.URL, &buf)
	require.NoError(t, err, "unable to create plik request")

	req.Header.Set("Content-Type", multipartWriter.FormDataContentType())

	resp, err := pc.makeRequest(req)
	require.NoError(t, err, "unable to make quick request (%s) %s", req.Method, req.URL.String())
	require.Equal(t, 200, resp.StatusCode, "invalid HTTP response status %s", resp.Status)

	defer func() { _ = resp.Body.Close() }()
	respBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err, "unable to read response body")

	// The URL should contain encoded special characters
	rawURL := strings.TrimSpace(string(respBody))
	require.Contains(t, rawURL, "%23", "# should be encoded in quick mode URL")

	u, err := url.Parse(rawURL)
	require.NoError(t, err, "unable to parse url from response body")

	// Downloading via the encoded URL should work
	req, err = http.NewRequest("GET", u.String(), nil)
	require.NoError(t, err, "unable to create new request")
	resp, err = pc.makeRequest(req)
	require.NoError(t, err, "unable to download file via quick mode URL")
	require.Equal(t, 200, resp.StatusCode, "invalid HTTP response status %s", resp.Status)

	defer func() { _ = resp.Body.Close() }()
	respBody, err = io.ReadAll(resp.Body)
	require.NoError(t, err, "unable to read response body")

	require.Equal(t, content, string(respBody), "invalid file content")
}

func TestEmptyFile(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload, file, err := pc.UploadReader("empty.txt", bytes.NewBufferString(""))
	require.NoError(t, err, "unable to upload empty file")
	require.NotNil(t, upload, "invalid nil upload")
	require.NotNil(t, file, "invalid nil file")

	reader, err := pc.downloadFile(upload.Metadata(), file.Metadata())
	require.NoError(t, err, "unable to download empty file")
	content, err := io.ReadAll(reader)
	require.NoError(t, err, "unable to read empty file")
	require.Equal(t, "", string(content), "empty file content should be empty")
	require.Equal(t, 0, len(content), "empty file size should be 0")
}

func TestEmptyFileOneShot(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	pc.OneShot = true

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload, file, err := pc.UploadReader("empty.txt", bytes.NewBufferString(""))
	require.NoError(t, err, "unable to upload empty file")

	require.True(t, upload.Metadata().OneShot, "invalid upload non oneshot")

	reader, err := pc.downloadFile(upload.Metadata(), file.Metadata())
	require.NoError(t, err, "unable to download empty file")
	content, err := io.ReadAll(reader)
	require.NoError(t, err, "unable to read empty file")
	require.Equal(t, "", string(content), "empty file content should be empty")

	_, err = pc.downloadFile(upload.Metadata(), file.Metadata())
	require.Error(t, err, "missing error")
	require.Contains(t, err.Error(), fmt.Sprintf("file %s (%s) is not available : deleted", file.Name, file.metadata.ID), "invalid error")
}

func TestEmptyFileStream(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	pc.Stream = true

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload := pc.NewUpload()
	file := upload.AddFileFromReader("empty.txt", bytes.NewBufferString(""))

	err = upload.Create()
	require.NoError(t, err, "unable to create upload")
	require.True(t, upload.Stream, "invalid stream flag")

	// A 0-byte stream completes almost instantly — the upload pipe closes
	// immediately and the file transitions to "deleted" before any download
	// can connect.  This is expected behavior: streaming is ephemeral.
	err = upload.Upload()
	require.NoError(t, err, "unable to upload empty file in stream mode")

	// The file should already be deleted
	_, err = pc.downloadFile(upload.Metadata(), file.Metadata())
	require.Error(t, err, "missing error")
	require.Contains(t, err.Error(), fmt.Sprintf("file %s (%s) is not available : deleted", file.Name, file.metadata.ID), "invalid error")
}
