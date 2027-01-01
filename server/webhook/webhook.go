// Package webhook tells another program that a file has arrived
package webhook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/dustin/go-humanize"
	"github.com/root-gg/logger"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/data"
	data_file "github.com/root-gg/plik/server/data/file"
	"github.com/root-gg/plik/server/metadata"
)

const (
	maxCalls   = 5    // At the same time
	maxWaiting = 1000 // The next messages are dropped
	timeout    = 10 * time.Second
)

// eventFileUploaded is sent once a file can be downloaded
const eventFileUploaded = "file.uploaded"

// Webhook sends a message to WebhookURL for each file that arrives
type Webhook struct {
	config          *common.Configuration
	metadataBackend *metadata.Backend
	dataBackend     data.Backend
	metrics         *common.PlikMetrics
	log             *logger.Logger
	client          *http.Client
	files           chan *common.File
	stop            chan struct{}
}

// message is the body of a call
type message struct {
	Event     string    `json:"event"`
	Timestamp time.Time `json:"timestamp"`

	// The same sentence twice: Slack and Telegram read text, Gotify and Apprise read message
	Text    string `json:"text"`
	Message string `json:"message"`
	URL     string `json:"url,omitempty"`

	// Left out when WebhookMetadata is false
	File   *messageFile   `json:"file,omitempty"`
	Upload *common.Upload `json:"upload,omitempty"`
	Owner  *common.User   `json:"owner,omitempty"`
}

// messageFile is a file of the API, and where to read it
type messageFile struct {
	*common.File
	URL  string `json:"url,omitempty"`
	Path string `json:"path,omitempty"`
}

// New starts a webhook, Stop ends it
func New(config *common.Configuration, metadataBackend *metadata.Backend, dataBackend data.Backend, metrics *common.PlikMetrics) *Webhook {
	w := &Webhook{
		config:          config,
		metadataBackend: metadataBackend,
		dataBackend:     dataBackend,
		metrics:         metrics,
		log:             config.NewLogger(),
		files:           make(chan *common.File, maxWaiting),
		stop:            make(chan struct{}),
	}

	// A redirect is an error: the message must not go to another address
	w.client = &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	for range maxCalls {
		go w.run()
	}
	return w
}

// Stop ends the webhook, the messages that wait are lost
func (w *Webhook) Stop() {
	close(w.stop)
	if lost := len(w.files); lost > 0 {
		w.log.Warningf("%d webhook messages are lost", lost)
	}
}

// FileUploaded sends a message about this file. It never makes the sender of the file wait.
func (w *Webhook) FileUploaded(file *common.File) {
	select {
	case w.files <- &common.File{ID: file.ID, UploadID: file.UploadID}: // The rest can be big: the sender writes the reference
	default:
		w.metrics.UpdateWebhookMetrics(common.WebhookDropped)
		w.log.Warningf("too many webhook messages are waiting, the one for file %s from upload %s is dropped", file.ID, file.UploadID)
	}
}

func (w *Webhook) run() {
	for {
		select {
		case file := <-w.files:
			w.send(file)
		case <-w.stop:
			return
		}
	}
}

func (w *Webhook) send(file *common.File) {
	message, err := w.newMessage(file)
	if err == nil {
		if message == nil {
			return
		}
		err = w.post(message)
	}
	if err != nil {
		w.metrics.UpdateWebhookMetrics(common.WebhookError)
		w.log.Warningf("unable to send the webhook message for file %s from upload %s : %s", file.ID, file.UploadID, err)
		return
	}
	w.metrics.UpdateWebhookMetrics(common.WebhookSuccess)
}

// newMessage returns nil if the upload has been removed in the meantime
func (w *Webhook) newMessage(uploaded *common.File) (m *message, err error) {
	upload, err := w.metadataBackend.GetUpload(uploaded.UploadID)
	if err != nil || upload == nil {
		return nil, err
	}

	// Read now and not when the file arrived: the message of the last file shows that all of them are there
	upload.Files, err = w.metadataBackend.GetFiles(upload.ID)
	if err != nil {
		return nil, err
	}
	file := &messageFile{File: upload.GetFile(uploaded.ID)}
	if file.File == nil {
		return nil, nil
	}

	// A login can be an email address, like jane@example.com with Google
	var owner *common.User
	if w.config.WebhookMetadata && upload.User != "" {
		owner, err = w.metadataBackend.GetUser(upload.User)
		if err != nil {
			return nil, err
		}
	}

	m = &message{Event: eventFileUploaded, Timestamp: time.Now()}

	// Without PlikDomain, Plik doesn't know its own address
	if w.config.GetPlikDomain() != nil {
		m.URL = w.config.GetServerURL().String() + upload.GetURLPath()
		// To read a one-shot file deletes it
		if !upload.OneShot {
			file.URL = w.config.GetFileURL(upload, file.File)
		}
	}

	m.Text = fmt.Sprintf("%s (%s)", cleanName(file.Name), humanize.Bytes(uint64(file.Size)))
	if owner != nil {
		m.Text += " from " + cleanName(owner.Login)
	}
	if m.URL != "" {
		m.Text += " " + m.URL
	}
	m.Message = m.Text

	if !w.config.WebhookMetadata {
		return m, nil
	}

	if backend, ok := w.dataBackend.(*data_file.Backend); ok {
		file.Path, err = backend.GetPath(file.File)
		if err != nil {
			return nil, err
		}
	}

	m.File, m.Upload, m.Owner = file, upload, owner
	w.removeSecrets(upload)
	return m, nil
}

// removeSecrets keeps the user, the IP address and the download counters, which Sanitize hides from visitors
func (w *Webhook) removeSecrets(upload *common.Upload) {
	user, remoteIP := upload.User, upload.RemoteIP
	upload.IsAdmin = true
	upload.Sanitize(w.config)
	upload.IsAdmin, upload.UploadToken = false, ""
	upload.User, upload.RemoteIP = user, remoteIP
}

func (w *Webhook) post(m *message) error {
	body, err := json.Marshal(m)
	if err != nil {
		return err
	}

	resp, err := w.client.Post(w.config.WebhookURL, "application/json", bytes.NewReader(body))
	if err != nil {
		// Always a *url.Error, whose text has the address of the webhook. It can hold a secret.
		return errors.Unwrap(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("HTTP status %d", resp.StatusCode)
	}
	return nil
}

// chatCommands are harmless with other brackets, or an invisible space after the @:
//   - <!channel> and @everyone notify everybody
//   - [invoice](https://evil.example.com) hides a link
var chatCommands = strings.NewReplacer("<", "(", ">", ")", "[", "(", "]", ")", "@", "@\u200b")

// cleanName makes the name of a file or a user safe to show in a chat
func cleanName(name string) string {
	// Line breaks, and characters that change the direction of the text
	name = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, name)

	if runes := []rune(name); len(runes) > 80 {
		name = string(runes[:79]) + "…"
	}
	return chatCommands.Replace(name)
}
