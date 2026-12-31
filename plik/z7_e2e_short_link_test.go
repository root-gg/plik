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

// get returns the status and the body of a GET request
func get(t *testing.T, link string) (status int, body string) {
	resp, err := http.Get(link)
	require.NoError(t, err, "unable to execute request")
	defer func() { _ = resp.Body.Close() }()

	content, err := io.ReadAll(resp.Body)
	require.NoError(t, err, "unable to read response body")
	return resp.StatusCode, string(content)
}

func TestShortLink(t *testing.T) {
	ps, pc := newPlikServerAndClient()
	defer shutdown(ps)

	err := startWithClient(ps, pc)
	require.NoError(t, err, "unable to start plik server")

	for length, pattern := range map[int]string{
		8:  "^[0-9a-hjkmnp-tv-z]{4}-[0-9a-hjkmnp-tv-z]{4}$",
		12: "^[0-9a-hjkmnp-tv-z]{4}-[0-9a-hjkmnp-tv-z]{4}-[0-9a-hjkmnp-tv-z]{4}$",
	} {
		ps.GetConfig().ShortLinkLength = length

		upload := pc.NewUpload()
		upload.ShortLink = true
		file := upload.AddFileFromReader("my file.txt", bytes.NewBufferString("data"))
		err = upload.Upload()
		require.NoError(t, err, "unable to upload file")

		require.NotNil(t, upload.Metadata().ShortID, "missing short ID")
		shortID := *upload.Metadata().ShortID
		require.Regexp(t, pattern, shortID, "invalid short ID")

		uploadURL, err := upload.GetURL()
		require.NoError(t, err, "unable to get upload URL")
		require.Equal(t, pc.URL+"/"+shortID, uploadURL.String(), "invalid upload URL")

		fileURL, err := file.GetURL()
		require.NoError(t, err, "unable to get file URL")
		require.Equal(t, pc.URL+"/"+shortID+"/my%20file.txt", fileURL.String(), "invalid file URL")

		// Letter case doesn't matter
		for _, id := range []string{shortID, strings.ToUpper(shortID)} {
			status, body := get(t, pc.URL+"/"+id+"/my%20file.txt")
			require.Equal(t, http.StatusOK, status, "invalid response status code")
			require.Equal(t, "data", body, "invalid file content")

			for _, path := range []string{"/" + id + "/my%20file.txt", "/archive/" + id + "/archive.zip"} {
				resp, err := http.Head(pc.URL + path)
				require.NoError(t, err, "unable to execute request")
				require.Equal(t, "no-cache", resp.Header.Get("Cache-Control"), "a CDN could keep the old content of %s", path)
			}

			// The API takes the short ID too, and the upload keeps its short link
			sameUpload, err := pc.GetUpload(id)
			require.NoError(t, err, "unable to get upload")
			require.Equal(t, upload.ID(), sameUpload.ID(), "invalid upload")
			require.True(t, sameUpload.ShortLink, "missing short link")
		}

		status, body := get(t, pc.URL+"/"+shortID+"/other.txt")
		require.Equal(t, http.StatusNotFound, status, "invalid response status code")
		require.Equal(t, "file other.txt not found\n", body, "invalid error")
	}

	status, _ := get(t, pc.URL+"/0000-0000/my%20file.txt")
	require.Equal(t, http.StatusNotFound, status, "invalid response status code")

	upload := pc.NewUpload()
	err = upload.Create()
	require.NoError(t, err, "unable to create upload")
	require.Nil(t, upload.Metadata().ShortID, "unexpected short ID")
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
		status, body := get(t, link)
		require.Equal(t, http.StatusUnauthorized, status, "invalid response status code")
		require.NotContains(t, body, "filename", "invalid error")
	}

	fileURL.User = url.UserPassword("login", "password")
	status, body := get(t, fileURL.String())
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

	status, body := get(t, strings.TrimSpace(string(link)))
	require.Equal(t, http.StatusOK, status, "invalid response status code")
	require.Equal(t, "data", body, "invalid file content")
}
