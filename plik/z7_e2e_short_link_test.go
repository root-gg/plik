package plik

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
)

// getWithoutRedirect returns the status, the body and the Location header of a GET request
func getWithoutRedirect(t *testing.T, link string) (status int, body string, location string) {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(link)
	require.NoError(t, err, "unable to execute request")
	defer func() { _ = resp.Body.Close() }()

	content, err := io.ReadAll(resp.Body)
	require.NoError(t, err, "unable to read response body")
	return resp.StatusCode, string(content), resp.Header.Get("Location")
}

func TestShortLink(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload := pc.NewUpload()
	upload.ShortLink = true
	file := upload.AddFileFromReader("my file.txt", bytes.NewBufferString("data"))
	err = upload.Upload()
	require.NoError(t, err, "unable to upload file")

	require.NotNil(t, upload.Metadata().ShortID, "missing short ID")
	shortID := *upload.Metadata().ShortID
	require.Regexp(t, "^[0-9a-hjkmnp-tv-z]{4}-[0-9a-hjkmnp-tv-z]{4}$", shortID, "invalid short ID")

	uploadURL, err := upload.GetURL()
	require.NoError(t, err, "unable to get upload URL")
	require.Equal(t, pc.URL+"/"+shortID, uploadURL.String(), "invalid upload URL")

	fileURL, err := file.GetURL()
	require.NoError(t, err, "unable to get file URL")
	require.Equal(t, pc.URL+"/"+shortID+"/my%20file.txt", fileURL.String(), "invalid file URL")

	status, _, location := getWithoutRedirect(t, uploadURL.String())
	require.Equal(t, http.StatusFound, status, "invalid response status code")
	require.Equal(t, "/#/?id="+upload.ID(), location, "invalid redirect")

	// Letter case doesn't matter
	for _, id := range []string{shortID, strings.ToUpper(shortID)} {
		status, body, _ := getWithoutRedirect(t, pc.URL+"/"+id+"/my%20file.txt")
		require.Equal(t, http.StatusOK, status, "invalid response status code")
		require.Equal(t, "data", body, "invalid file content")
	}

	status, body, _ := getWithoutRedirect(t, pc.URL+"/"+shortID+"/other.txt")
	require.Equal(t, http.StatusNotFound, status, "invalid response status code")
	require.Equal(t, "file other.txt not found\n", body, "invalid error")

	// An upload fetched from the server keeps its short link
	upload, err = pc.GetUpload(upload.ID())
	require.NoError(t, err, "unable to get upload")
	require.True(t, upload.ShortLink, "missing short link")
}

func TestShortLinkLength(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	ps.GetConfig().ShortLinkLength = 12

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload := pc.NewUpload()
	upload.ShortLink = true
	file := upload.AddFileFromReader("filename", bytes.NewBufferString("data"))
	err = upload.Upload()
	require.NoError(t, err, "unable to upload file")

	fileURL, err := file.GetURL()
	require.NoError(t, err, "unable to get file URL")
	require.Regexp(t, "/[0-9a-z]{4}-[0-9a-z]{4}-[0-9a-z]{4}/filename$", fileURL.String(), "invalid file URL")

	status, body, _ := getWithoutRedirect(t, fileURL.String())
	require.Equal(t, http.StatusOK, status, "invalid response status code")
	require.Equal(t, "data", body, "invalid file content")
}

func TestShortLinkStream(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload := pc.NewUpload()
	upload.ShortLink = true
	upload.Stream = true
	file := upload.AddFileFromReader("filename", bytes.NewBufferString("data"))
	err = upload.Create()
	require.NoError(t, err, "unable to create upload")

	uploadURL, err := upload.GetURL()
	require.NoError(t, err, "unable to get upload URL")
	require.Equal(t, pc.URL+"/"+*upload.Metadata().ShortID, uploadURL.String(), "invalid upload URL")

	fileURL, err := file.GetURL()
	require.NoError(t, err, "unable to get file URL")
	require.Contains(t, fileURL.String(), "/stream/"+upload.ID()+"/", "a streamed file should keep its long link")
}

func TestShortLinkUnknown(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload, _, err := pc.UploadReader("filename", bytes.NewBufferString("data"))
	require.NoError(t, err, "unable to upload file")
	require.Nil(t, upload.Metadata().ShortID, "unexpected short ID")

	status, _, _ := getWithoutRedirect(t, pc.URL+"/0000-0000/filename")
	require.Equal(t, http.StatusNotFound, status, "invalid response status code")

	// The page displays the error
	status, _, location := getWithoutRedirect(t, pc.URL+"/0000-0000")
	require.Equal(t, http.StatusFound, status, "invalid response status code")
	require.Equal(t, "/#/?id=0000-0000", location, "invalid redirect")
}

func TestShortLinkPassword(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload := pc.NewUpload()
	upload.ShortLink = true
	upload.Login = "login"
	upload.Password = "password"
	file := upload.AddFileFromReader("filename", bytes.NewBufferString("data"))
	err = upload.Upload()
	require.NoError(t, err, "unable to upload file")

	fileURL, err := file.GetURL()
	require.NoError(t, err, "unable to get file URL")

	// The answer must not tell which files exist
	for _, link := range []string{fileURL.String(), fileURL.String() + "2"} {
		status, body, _ := getWithoutRedirect(t, link)
		require.Equal(t, http.StatusUnauthorized, status, "invalid response status code")
		require.NotContains(t, body, "filename", "invalid error")
	}

	fileURL.User = url.UserPassword("login", "password")
	status, body, _ := getWithoutRedirect(t, fileURL.String())
	require.Equal(t, http.StatusOK, status, "invalid response status code")
	require.Equal(t, "data", body, "invalid file content")
}

func TestShortLinkDisabled(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	ps.GetConfig().FeatureShortLink = common.FeatureDisabled

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	upload := pc.NewUpload()
	upload.ShortLink = true
	err = upload.Create()
	common.RequireError(t, err, "short links are disabled")
}

func TestShortLinkForcedQuickUpload(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	ps.GetConfig().FeatureShortLink = common.FeatureForced

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, err := writer.CreateFormFile("file", "filename")
	require.NoError(t, err, "unable to create form file")
	_, err = part.Write([]byte("data"))
	require.NoError(t, err, "unable to write form file")
	require.NoError(t, writer.Close(), "unable to close form")

	resp, err := http.Post(pc.URL, writer.FormDataContentType(), &form)
	require.NoError(t, err, "unable to upload file")
	defer func() { _ = resp.Body.Close() }()
	link, err := io.ReadAll(resp.Body)
	require.NoError(t, err, "unable to read response body")
	require.Regexp(t, "/[0-9a-z]{4}-[0-9a-z]{4}/filename\n$", string(link), "invalid link")

	status, body, _ := getWithoutRedirect(t, strings.TrimSpace(string(link)))
	require.Equal(t, http.StatusOK, status, "invalid response status code")
	require.Equal(t, "data", body, "invalid file content")
}
