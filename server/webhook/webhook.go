// Package webhook tells another program that a file has arrived, and can wait for its answer
package webhook

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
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

	// When blocking
	blockingTimeout = time.Hour // To scan 100 GB or process a video takes time
	minDelay        = time.Second
	maxDelay        = 30 * time.Second
	reservation     = time.Minute // Extended during the call. After a crash, the file waits until its end.
)

// eventFileUploaded is sent once a file has arrived
const eventFileUploaded = "file.uploaded"

// Webhook sends a message to WebhookURL for each file that arrives
//
// With WebhookBlocking, the file is "processing" until the webhook answers what to do with it.
type Webhook struct {
	config          *common.Configuration
	metadataBackend *metadata.Backend
	dataBackend     data.Backend
	metrics         *common.PlikMetrics
	log             *logger.Logger
	client          *http.Client
	files           chan *common.File
	arrived         chan struct{} // When blocking, the files are in the database: this wakes up the workers

	// To stop
	ctx     context.Context
	cancel  context.CancelFunc
	workers sync.WaitGroup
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

// answer is what the webhook decides, when blocking
type answer struct {
	Status string `json:"status"` // uploaded, removed or processing
	Reason string `json:"reason"` // Why the file is removed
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
		arrived:         make(chan struct{}, maxCalls),
	}
	w.ctx, w.cancel = context.WithCancel(context.Background())

	// A redirect is an error: the message must not go to another address
	w.client = &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	run := w.run
	if config.WebhookBlocking {
		w.client.Timeout = blockingTimeout
		run = w.runBlocking
	}
	for range maxCalls {
		w.workers.Go(run)
	}
	return w
}

// Stop ends the webhook. The messages that wait are lost, unless it's blocking.
func (w *Webhook) Stop() {
	w.cancel()
	w.workers.Wait()
	if lost := len(w.files); lost > 0 {
		w.log.Warningf("%d webhook messages are lost", lost)
	}
}

// FileUploaded sends a message about this file. It never makes the sender of the file wait.
func (w *Webhook) FileUploaded(file *common.File) {
	if w.config.WebhookBlocking {
		// A year ago, to pass before the files that have already failed: they can be many, and would block the new ones
		err := w.metadataBackend.UpdateFileWebhookAt(file, time.Now().AddDate(-1, 0, 0))
		if err != nil {
			w.log.Warningf("file %s from upload %s is sent to the webhook later : %s", file.ID, file.UploadID, err)
		}
		select {
		case w.arrived <- struct{}{}:
		default: // All the workers are busy or already know
		}
		return
	}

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
			_, _ = w.send(file)
		case <-w.ctx.Done():
			return
		}
	}
}

// runBlocking calls the webhook for the files that wait, one by one
func (w *Webhook) runBlocking() {
	delay := minDelay
	for w.ctx.Err() == nil {
		file, err := w.metadataBackend.NextProcessingFile(time.Now().Add(reservation))
		if err != nil {
			w.log.Warningf("unable to get the next file for the webhook : %s", err)
		}
		if file == nil {
			w.wait(maxDelay)
			continue
		}

		isNew := file.WebhookAt < time.Now().AddDate(0, -1, 0).Unix() // See FileUploaded
		if w.ask(file, delay) == nil {
			delay = minDelay
			continue
		}
		if isNew {
			continue // The problem may be this file: the next new ones don't wait because of it
		}

		// The webhook is probably down, and would fail for the next file too
		w.wait(delay)
		delay = min(2*delay, maxDelay)
	}
}

// wait returns before the end of the delay if a file arrives: a new file is always tried at once
func (w *Webhook) wait(delay time.Duration) {
	select {
	case <-w.arrived:
	case <-time.After(delay):
	case <-w.ctx.Done():
	}
}

// ask calls the webhook and does what it decides. Without a decision, the file goes back to the end of the line.
func (w *Webhook) ask(file *common.File, delay time.Duration) error {
	ctx, cancel := context.WithCancel(w.ctx)
	defer cancel()
	go w.keepReserved(ctx, file)

	answer, err := w.send(file)
	if err != nil {
		return errors.Join(err, w.metadataBackend.UpdateFileWebhookAt(file, time.Now().Add(delay)))
	}
	if answer == nil {
		return nil
	}
	if answer.Status != common.FileProcessing {
		err = w.apply(answer, file)
		if err == nil {
			return nil
		}
		w.log.Warningf("unable to set the status %s of file %s from upload %s : %s", answer.Status, file.ID, file.UploadID, err)
	}
	return w.metadataBackend.UpdateFileWebhookAt(file, time.Now().Add(maxDelay))
}

// keepReserved prevents the other workers and servers from sending the file too, until ctx is done
func (w *Webhook) keepReserved(ctx context.Context, file *common.File) {
	for {
		select {
		case <-time.After(reservation / 3):
			err := w.metadataBackend.UpdateFileWebhookAt(file, time.Now().Add(reservation))
			if err != nil {
				w.log.Warningf("unable to reserve file %s from upload %s : %s", file.ID, file.UploadID, err)
			}
		case <-ctx.Done():
			return
		}
	}
}

// send returns the answer of the webhook when blocking. Without error nor answer, nobody needs the message anymore.
func (w *Webhook) send(file *common.File) (a *answer, err error) {
	message, err := w.newMessage(file)
	if err == nil {
		if message == nil {
			return nil, nil
		}
		a, err = w.post(message)
	}
	if err != nil {
		w.metrics.UpdateWebhookMetrics(common.WebhookError)
		w.log.Warningf("unable to send the webhook message for file %s from upload %s : %s", file.ID, file.UploadID, err)
		return nil, err
	}
	w.metrics.UpdateWebhookMetrics(common.WebhookSuccess)
	return a, nil
}

// apply shows or removes the file. Once removed, the next cleaning deletes its content.
func (w *Webhook) apply(a *answer, file *common.File) error {
	file.Status = a.Status
	if a.Status == common.FileRemoved {
		file.Reason = cut(a.Reason, 200)
	} else if err := w.countAgain(file); err != nil {
		return err
	}
	file.WebhookAt = 0
	return w.metadataBackend.UpdateFile(file, common.FileProcessing)
}

// countAgain updates the size and the checksum: the webhook can change the file on the disk, to add a watermark for example
func (w *Webhook) countAgain(file *common.File) error {
	path, err := w.getPath(file)
	if err != nil || path == "" {
		return err
	}
	content, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = content.Close() }()

	hash := md5.New()
	file.Size, err = io.Copy(hash, content)
	file.Md5 = fmt.Sprintf("%x", hash.Sum(nil))
	return err
}

// getPath returns where the file is on the disk, or nothing if it's stored elsewhere
func (w *Webhook) getPath(file *common.File) (string, error) {
	if backend, ok := w.dataBackend.(*data_file.Backend); ok {
		return backend.GetPath(file)
	}
	return "", nil
}

// newMessage returns nil if nobody needs the message anymore: the file has been removed in the meantime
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
	if file.File == nil || (w.config.WebhookBlocking && file.Status != common.FileProcessing) {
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
		// To read a one-shot file deletes it, unless it still waits for the answer
		if !upload.OneShot || w.config.WebhookBlocking {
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

	file.Path, err = w.getPath(file.File)
	if err != nil {
		return nil, err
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
	upload.IsAdmin = false
	if !w.config.WebhookBlocking {
		// Only needed to read a file that waits for the answer
		upload.UploadToken = ""
	}
	upload.User, upload.RemoteIP = user, remoteIP
}

// post returns the answer of the webhook when blocking, nil otherwise
func (w *Webhook) post(m *message) (a *answer, err error) {
	body, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(w.ctx, http.MethodPost, w.config.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.client.Do(req)
	if err != nil {
		// Always a *url.Error, whose text has the address of the webhook. It can hold a secret.
		return nil, errors.Unwrap(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("HTTP status %d", resp.StatusCode)
	}
	if !w.config.WebhookBlocking {
		return nil, nil
	}

	a = &answer{}
	err = json.NewDecoder(resp.Body).Decode(a)
	if err != nil {
		return nil, fmt.Errorf("invalid answer : %s", err)
	}
	switch a.Status {
	case common.FileUploaded, common.FileRemoved, common.FileProcessing:
		return a, nil
	default:
		return nil, fmt.Errorf("invalid status %.20q in the answer", a.Status)
	}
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

	return chatCommands.Replace(cut(name, 80))
}

// cut returns the first characters of a long text
func cut(text string, length int) string {
	if runes := []rune(text); len(runes) > length {
		return string(runes[:length-1]) + "…"
	}
	return text
}
