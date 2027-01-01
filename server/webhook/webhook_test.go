package webhook

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	data_file "github.com/root-gg/plik/server/data/file"
	"github.com/root-gg/plik/server/metadata"
)

// newTestWebhook returns a webhook without its workers, the tests call send and newMessage themselves
func newTestWebhook(t *testing.T, config *common.Configuration) (w *Webhook, logs *bytes.Buffer) {
	logs = &bytes.Buffer{}
	config.LogOutput = logs
	require.NoError(t, config.Initialize())

	metadataBackend, err := metadata.NewBackend(&metadata.Config{Driver: "sqlite3", ConnectionString: filepath.Join(t.TempDir(), "plik.db")}, config.NewLogger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = metadataBackend.Shutdown() })

	dataBackend := data_file.NewBackend(&data_file.Config{Directory: "files"})
	w = New(config, metadataBackend, dataBackend, common.NewPlikMetrics())
	w.Stop()
	return w, logs
}

// createUpload creates an upload of Jane with two files, the second one is still missing
func createUpload(t *testing.T, w *Webhook, upload *common.Upload) *common.File {
	user := common.NewUser(common.ProviderLocal, "jane")
	user.Login = "jane"
	user.Email = "jane@example.com"
	user.Password = "secret-hash"
	require.NoError(t, w.metadataBackend.CreateUser(user))

	upload.User = user.ID
	file := upload.NewFile()
	file.Name = "beach.jpg"
	file.Size = 2980000
	file.Status = common.FileUploaded
	file.Downloads = 2
	upload.NewFile().Name = "sunset.jpg"
	upload.InitializeForTests()
	require.NoError(t, w.metadataBackend.CreateUpload(upload))
	return file
}

func getResult(t *testing.T, w *Webhook, result string) (count int) {
	families, err := w.metrics.GetRegistry().Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() != "plik_webhook_request_total" {
			continue
		}
		for _, metric := range family.Metric {
			if metric.Label[0].GetValue() == result {
				return int(metric.Counter.GetValue())
			}
		}
	}
	require.Fail(t, "missing metric", result)
	return 0
}

func TestMessage(t *testing.T) {
	config := common.NewConfiguration()
	config.PlikDomain = "https://plik.example.com"
	w, _ := newTestWebhook(t, config)

	upload := common.NewUpload()
	upload.RemoteIP = "203.0.113.7"
	upload.Token = "secret-api-token"
	upload.Login = "secret-login"
	upload.Password = "secret-password"
	upload.UploadToken = "secret-upload-token"
	file := createUpload(t, w, upload)

	message, err := w.newMessage(file)
	require.NoError(t, err)
	body, err := json.Marshal(message)
	require.NoError(t, err)
	require.NotContains(t, string(body), "secret")

	path, err := filepath.Abs("files/" + file.ID[:2] + "/" + file.ID)
	require.NoError(t, err)
	text := "beach.jpg (3.0 MB) from jane https://plik.example.com/#/?id=" + upload.ID

	result := struct {
		Event, Text, Message, URL string
		File                      struct {
			ID, FileName, Status, URL, Path string
			FileSize                        int
		}
		Upload struct {
			ID, User, UploadIP string
			Files              []struct {
				FileName, Status string
				Downloads        int
			}
		}
		Owner struct{ Login, Email string }
	}{}
	require.NoError(t, json.Unmarshal(body, &result))
	require.Equal(t, "file.uploaded", result.Event)
	require.Equal(t, text, result.Text)
	require.Equal(t, text, result.Message)
	require.Equal(t, "https://plik.example.com/#/?id="+upload.ID, result.URL)

	require.Equal(t, file.ID, result.File.ID)
	require.Equal(t, "beach.jpg", result.File.FileName)
	require.Equal(t, 2980000, result.File.FileSize)
	require.Equal(t, "https://plik.example.com/file/"+upload.ID+"/"+file.ID+"/beach.jpg", result.File.URL)
	require.Equal(t, path, result.File.Path)

	require.Equal(t, upload.ID, result.Upload.ID)
	require.Equal(t, "local:jane", result.Upload.User)
	require.Equal(t, "203.0.113.7", result.Upload.UploadIP)
	require.Len(t, result.Upload.Files, 2)
	require.Equal(t, common.FileUploaded, result.Upload.Files[0].Status)
	require.Equal(t, 2, result.Upload.Files[0].Downloads)
	require.Equal(t, common.FileMissing, result.Upload.Files[1].Status)
	require.Equal(t, "jane@example.com", result.Owner.Email)
}

func TestMessageWithoutMetadata(t *testing.T) {
	config := common.NewConfiguration()
	config.PlikDomain = "https://plik.example.com"
	config.WebhookMetadata = false
	w, _ := newTestWebhook(t, config)

	message, err := w.newMessage(createUpload(t, w, common.NewUpload()))
	require.NoError(t, err)
	body, err := json.Marshal(message)
	require.NoError(t, err)

	require.NotContains(t, string(body), "jane")

	result := map[string]any{}
	require.NoError(t, json.Unmarshal(body, &result))
	require.Len(t, result, 5)
	for _, name := range []string{"event", "timestamp", "text", "message", "url"} {
		require.Contains(t, result, name)
	}
}

func TestMessageLinks(t *testing.T) {
	// To open the link of a one-shot file deletes it
	config := common.NewConfiguration()
	config.PlikDomain = "https://plik.example.com"
	w, _ := newTestWebhook(t, config)
	upload := common.NewUpload()
	upload.OneShot = true
	message, err := w.newMessage(createUpload(t, w, upload))
	require.NoError(t, err)
	require.NotEmpty(t, message.URL)
	require.Empty(t, message.File.URL)

	// Plik doesn't know its own address
	w, _ = newTestWebhook(t, common.NewConfiguration())
	message, err = w.newMessage(createUpload(t, w, common.NewUpload()))
	require.NoError(t, err)
	require.Equal(t, "beach.jpg (3.0 MB) from jane", message.Text)
	require.Empty(t, message.URL)
	require.Empty(t, message.File.URL)
}

func TestMessageUploadRemoved(t *testing.T) {
	w, _ := newTestWebhook(t, common.NewConfiguration())
	upload := common.NewUpload()
	file := createUpload(t, w, upload)
	require.NoError(t, w.metadataBackend.RemoveUpload(upload.ID))

	message, err := w.newMessage(file)
	require.NoError(t, err)
	require.Nil(t, message)
}

func TestSend(t *testing.T) {
	status := http.StatusNoContent
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		calls++
		login, password, _ := req.BasicAuth()
		require.Equal(t, "plik:secret", login+":"+password)
		require.Equal(t, "application/json", req.Header.Get("Content-Type"))
		body, _ := io.ReadAll(req.Body)
		require.True(t, json.Valid(body))
		resp.Header().Set("Location", "/secret")
		resp.WriteHeader(status)
	}))
	defer server.Close()

	config := common.NewConfiguration()
	config.WebhookURL = strings.Replace(server.URL, "http://", "http://plik:secret@", 1) + "/secret?token=secret"
	w, logs := newTestWebhook(t, config)
	file := createUpload(t, w, common.NewUpload())
	logs.Reset()

	w.send(file)
	require.Equal(t, 1, getResult(t, w, common.WebhookSuccess))
	require.Equal(t, 0, getResult(t, w, common.WebhookError))
	require.Empty(t, logs.String())

	// Not followed
	status = http.StatusTemporaryRedirect
	w.send(file)
	require.Equal(t, 2, calls)
	require.Equal(t, 1, getResult(t, w, common.WebhookError))
	require.Contains(t, logs.String(), "HTTP status 307")

	server.Close()
	w.send(file)
	require.Equal(t, 2, getResult(t, w, common.WebhookError))
	require.Contains(t, logs.String(), "connection refused")
	require.NotContains(t, logs.String(), "secret")
}

func TestFileUploaded(t *testing.T) {
	answer := make(chan struct{})
	sendAnswers := sync.OnceFunc(func() { close(answer) })
	calls := make(chan struct{}, maxCalls+maxWaiting)
	server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		calls <- struct{}{}
		<-answer
	}))
	defer server.Close()
	defer sendAnswers()

	config := common.NewConfiguration()
	config.WebhookURL = server.URL
	w, _ := newTestWebhook(t, config)
	config.LogOutput = io.Discard
	file := createUpload(t, w, common.NewUpload())

	w = New(config, w.metadataBackend, w.dataBackend, w.metrics)
	defer w.Stop()

	for range maxCalls {
		w.FileUploaded(file)
	}
	for range maxCalls {
		select {
		case <-calls:
		case <-time.After(5 * time.Second):
			require.Fail(t, "missing call")
		}
	}

	// All the calls are busy: the next messages wait, then are dropped
	for range maxWaiting + 1 {
		w.FileUploaded(file)
	}
	require.Empty(t, calls)
	require.Equal(t, 1, getResult(t, w, common.WebhookDropped))

	sendAnswers()
	require.Eventually(t, func() bool {
		return getResult(t, w, common.WebhookSuccess) == maxCalls+maxWaiting
	}, 30*time.Second, 10*time.Millisecond)
}

func TestCleanName(t *testing.T) {
	for name, expected := range map[string]string{
		"Été à la plage 🏖.jpg":  "Été à la plage 🏖.jpg",
		"a\nb\x00c\u202FPM":     "a bc PM",
		"photo\u202Egpj.exe":    "photogpj.exe",
		"<!channel>":            "(!channel)",
		"@everyone":             "@\u200beveryone",
		"[invoice](evil)":       "(invoice)(evil)",
		strings.Repeat("é", 80): strings.Repeat("é", 80),
		strings.Repeat("é", 81): strings.Repeat("é", 79) + "…",
	} {
		require.Equal(t, expected, cleanName(name))
	}
}
