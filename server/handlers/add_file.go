package handlers

import (
	"bufio"
	"bytes"
	"crypto/md5"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/gorilla/mux"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

type preprocessOutputReturn struct {
	size     int64
	md5sum   string
	mimeType string
	isText   bool
	err      error
}

// ageHeader is the first line of the files encrypted with age, unless --armor was used
const ageHeader = "age-encryption.org/v1\n"

// readFile return the name and the content of the file to add
//   - PUT /beach.jpg : the request body
//   - POST : the "file" part of a multipart form
func readFile(req *http.Request) (name string, content io.Reader, err error) {
	if req.Method == http.MethodPut {
		return mux.Vars(req)["filename"], req.Body, nil
	}

	multiPartReader, err := req.MultipartReader()
	if err != nil {
		return "", nil, fmt.Errorf("invalid multipart form : %s", err)
	}

	// Read multipart body until the "file" part
	for {
		part, err := multiPartReader.NextPart()
		if err == io.EOF {
			return "", nil, fmt.Errorf("missing file from multipart form")
		}
		if err != nil {
			return "", nil, fmt.Errorf("invalid multipart form : %s", err)
		}
		if part.FormName() == "file" {
			if part.FileName() == "" {
				return "", nil, fmt.Errorf("missing file name from multipart form")
			}
			return part.FileName(), part, nil
		}
	}
}

// AddFile add a file to an existing upload.
func AddFile(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	log := ctx.GetLogger()
	config := ctx.GetConfig()

	// Get upload from context
	upload := ctx.GetUpload()
	if upload == nil {
		panic("missing upload from context")
	}

	// Check authorization
	if !upload.IsAdmin {
		ctx.Forbidden("you are not allowed to add file to this upload")
		return
	}

	fileName, fileReader, err := readFile(req)
	if err != nil {
		ctx.BadRequest("%s", err)
		return
	}

	// Only the header is checked : without the passphrase the server can't tell more
	if upload.E2EE != "" || config.FeatureE2EE == common.FeatureForced {
		reader := bufio.NewReader(fileReader)
		header, _ := reader.Peek(len(ageHeader))
		if string(header) != ageHeader {
			ctx.BadRequest("only files encrypted with age are accepted, for example with plik --secure age")
			return
		}
		fileReader = reader
	}

	// Get file from context
	file := ctx.GetFile()
	if file == nil {
		// TODO two requests at the same time can exceed the limit or add the same name twice
		// THIS SHOULD BE A DB CONSTRAINT
		upload.Files, err = ctx.GetMetadataBackend().GetFiles(upload.ID)
		if err != nil {
			ctx.InternalServerError("unable to get upload files", err)
			return
		}

		// The file may have been declared when the upload was created
		declared := upload.GetFileByName(fileName)
		if declared != nil && declared.Status == common.FileMissing {
			file = declared
		}
	}

	if file == nil {
		if len(upload.Files) >= config.MaxFilePerUpload {
			ctx.BadRequest("maximum number file per upload reached, limit is %d", config.MaxFilePerUpload)
			return
		}

		// Create a new file object
		file, err = ctx.CreateFile(upload, &common.File{Name: fileName})
		if err != nil {
			ctx.BadRequest("unable to create file : %s", err.Error())
			return
		}

		// Update metadata
		err = ctx.GetMetadataBackend().CreateFile(file)
		if err != nil {
			ctx.InternalServerError("unable to create file", err)
			return
		}
	}

	// Update request logger prefix
	prefix := fmt.Sprintf("%s[%s]", log.Prefix, file.Name)
	log.SetPrefix(prefix)

	if file.Status != common.FileMissing {
		ctx.BadRequest("invalid file status %s, expected %s", file.Status, common.FileMissing)
		return
	}

	// Update file status
	err = ctx.GetMetadataBackend().UpdateFileStatus(file, file.Status, common.FileUploading)
	if err != nil {
		ctx.InternalServerError("unable to update file status", err)
		return
	}

	// Pipe file data from the request body to a preprocessing goroutine
	//  - Guess content type
	//  - Compute/Limit upload size
	//  - Compute md5sum
	preprocessReader, preprocessWriter := io.Pipe()
	preprocessOutputCh := make(chan preprocessOutputReturn)
	go preprocessor(ctx, fileReader, preprocessWriter, preprocessOutputCh)

	// Reset file.Size — the pre-populated value from createUpload is unreliable
	// (e.g. wrong for E2EE uploads where encryption changes the size).
	// The preprocessor goroutine will compute the actual size from the stream.
	file.Size = 0

	// Save file in the data backend
	backend := getUploadBackend(ctx, upload)

	// If the upload fails, delete what has been saved, then let the user send the file again
	reset := func() {
		err := backend.DeleteFile(file)
		if err != nil {
			log.Warningf("unable to delete file %s from upload %s : %s", file.ID, file.UploadID, err)
		}

		// Fails if the file was removed during the upload
		err = ctx.GetMetadataBackend().UpdateFileStatus(file, common.FileUploading, common.FileMissing)
		if err != nil {
			log.Warningf("unable to reset the status of file %s from upload %s : %s", file.ID, file.UploadID, err)
		}
	}

	err = backend.AddFile(file, preprocessReader)
	_ = preprocessReader.Close() // Ends the preprocessor if the data backend failed first

	// Get preprocessor goroutine output
	preprocessOutput := <-preprocessOutputCh

	if err != nil || preprocessOutput.err != nil {
		if preprocessOutput.err == nil || preprocessOutput.err == io.ErrClosedPipe {
			ctx.InternalServerError("unable to save file", err)
		} else {
			ctx.Error(preprocessOutput.err)
		}
		reset()
		return
	}

	// Fill-in file information
	file.Type = preprocessOutput.mimeType
	file.Size = preprocessOutput.size
	file.Md5 = preprocessOutput.md5sum
	file.IsText = preprocessOutput.isText

	// Update file status
	if upload.Stream {
		file.Status = common.FileDeleted
	} else if ctx.GetConfig().WebhookBlocking {
		file.Status = common.FileProcessing
		file.WebhookAt = time.Now().Add(time.Minute).Unix() // Not before the check of the quota below
	} else {
		file.Status = common.FileUploaded
	}

	// Update file metadata
	err = ctx.GetMetadataBackend().UpdateFile(file, common.FileUploading)
	if err != nil {
		ctx.InternalServerError("unable to update file metadata", err)
		reset()
		return
	}

	// Check user total uploaded size (user stats only takes stored files into account)
	err = ctx.CheckUserTotalUploadedSize()
	if err != nil {
		ctx.BadRequest(err.Error())
		// Stop the downloads before the content is deleted
		err = ctx.GetMetadataBackend().UpdateFileStatus(file, file.Status, common.FileUploading)
		if err != nil {
			log.Warningf("unable to refuse file %s from upload %s : %s", file.ID, file.UploadID, err)
			return
		}
		reset()
		return
	}

	addDailyStats(ctx, common.DailyStats{Files: 1, TotalSize: file.Size})

	// A streamed file is already gone
	if webhook := ctx.GetWebhook(); webhook != nil && !upload.Stream {
		webhook.FileUploaded(file)
	}

	if ctx.IsQuick() {
		// Do our best to print the file url in the response.
		fileURL := ctx.GetConfig().GetFileURL(upload, file)
		_, _ = resp.Write([]byte(fileURL + "\n"))
	} else {
		common.WriteJSONResponse(resp, file)
	}
}

// - Guess content type
// - Compute/Limit upload size
// - Compute md5sum
func preprocessor(ctx *context.Context, file io.Reader, preprocessWriter *io.PipeWriter, outputCh chan preprocessOutputReturn) {
	maxFileSize := ctx.GetMaxFileSize()

	var err error
	var totalBytes int64
	var mimeType string
	var isText bool
	var md5sum string

	md5Hash := md5.New()
	buf := make([]byte, 32*1024)

	eof := false
	for !eof {
		bytesRead := 0
		bytesRead, err = file.Read(buf)
		if err == io.EOF {
			eof = true
			err = nil
			if bytesRead <= 0 {
				break
			}
		} else if err != nil {
			err = common.NewHTTPError("unable to read data from request body", err, http.StatusInternalServerError)
			break
		}

		// Detect the content-type from the first bytes
		if totalBytes == 0 {
			if bytes.HasPrefix(buf[:bytesRead], []byte(ageHeader)) {
				mimeType = "application/octet-stream"
			} else {
				mimeType, isText = common.DetectMIME(buf[:bytesRead])
			}
		}

		// Increment size
		totalBytes += int64(bytesRead)

		// Check upload max size limit
		if maxFileSize > 0 && totalBytes > maxFileSize {
			err = common.NewHTTPError(fmt.Sprintf("file too big (limit is set to %s)", humanize.Bytes(uint64(maxFileSize))), nil, http.StatusBadRequest)
			break
		}

		// Compute md5sum
		_, err = md5Hash.Write(buf[:bytesRead])
		if err != nil {
			err = fmt.Errorf("%s", err.Error())
			break
		}

		// Forward data to the data backend
		_, err = preprocessWriter.Write(buf[:bytesRead])
		if err != nil {
			break
		}
	}

	if totalBytes == 0 {
		// Empty file, nothing has been read to detect the content-type from
		mimeType, isText = common.DetectMIME(nil)
	}

	// The data backend must not take a file cut by an error for a complete one
	_ = preprocessWriter.CloseWithError(err)

	if err != nil {
		outputCh <- preprocessOutputReturn{err: err}
	} else {
		md5sum = fmt.Sprintf("%x", md5Hash.Sum(nil))
		outputCh <- preprocessOutputReturn{size: totalBytes, md5sum: md5sum, mimeType: mimeType, isText: isText}
	}
}
