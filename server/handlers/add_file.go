package handlers

import (
	"bufio"
	"bytes"
	"crypto/md5"
	"fmt"
	"io"
	"net/http"

	"github.com/dustin/go-humanize"
	"github.com/gorilla/mux"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
	"github.com/root-gg/plik/server/data"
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
	} else if file.Name != fileName {
		ctx.BadRequest("invalid file name")
		return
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
	var backend data.Backend
	if upload.Stream {
		backend = ctx.GetStreamBackend()
	} else {
		backend = ctx.GetDataBackend()
	}

	cleanup := func() {
		err := purge(ctx, file)
		if err != nil {
			log.Warningf("%s", err.Error())
		}
	}

	err = backend.AddFile(file, preprocessReader)
	if err != nil {
		ctx.InternalServerError("unable to save file", err)
		if upload.Stream {
			// Stream uploads store nothing on disk — skip purge and reset to
			// FileMissing so the frontend can retry with the same file ID.
			err := ctx.GetMetadataBackend().UpdateFileStatus(file, common.FileUploading, common.FileMissing)
			if err != nil {
				log.Warningf("unable to reset stream file status : %s", err)
			}
		} else {
			cleanup()
		}
		return
	}

	// Get preprocessor goroutine output
	preprocessOutput := <-preprocessOutputCh
	if preprocessOutput.err != nil {
		// TODO : file status is left to common.FileUploading we should set it to some common.FileUploadError
		// TODO : or we can set it back to common.FileMissing if we are sure data backends will handle that
		handleHTTPError(ctx, preprocessOutput.err)
		cleanup()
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
	} else {
		file.Status = common.FileUploaded
	}

	// Update file metadata
	err = ctx.GetMetadataBackend().UpdateFile(file, common.FileUploading)
	if err != nil {
		ctx.InternalServerError("unable to update file metadata", err)
		cleanup()
		return
	}

	// Check user total uploaded size (user stats only takes uploaded files into account)
	err = ctx.CheckUserTotalUploadedSize()
	if err != nil {
		ctx.BadRequest(err.Error())
		cleanup()
		return
	}

	addDailyStats(ctx, common.DailyStats{Files: 1, TotalSize: file.Size})

	// Remove all private information (ip, data backend details, ...) before
	// sending metadata back to the client
	file.Sanitize()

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
func preprocessor(ctx *context.Context, file io.Reader, preprocessWriter io.WriteCloser, outputCh chan preprocessOutputReturn) {
	log := ctx.GetLogger()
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
			err = common.NewHTTPError("unable to read data from request body : %s", err, http.StatusInternalServerError)
			break
		}

		// Detect the content-type using the 512 first bytes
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
		bytesWritten, err := preprocessWriter.Write(buf[:bytesRead])
		if err != nil {
			err = fmt.Errorf("%s", err.Error())
			break
		}
		if bytesWritten != bytesRead {
			err = fmt.Errorf("invalid number of bytes written. Expected %d but got %d", bytesRead, bytesWritten)
			break
		}
	}

	if totalBytes == 0 {
		// Empty file, nothing has been read to detect the content-type from
		mimeType, isText = common.DetectMIME(nil)
	}

	errClose := preprocessWriter.Close()
	if errClose != nil {
		log.Warningf("unable to close preprocessWriter : %s", errClose)
	}

	if err != nil {
		outputCh <- preprocessOutputReturn{err: err}
	} else {
		md5sum = fmt.Sprintf("%x", md5Hash.Sum(nil))
		outputCh <- preprocessOutputReturn{size: totalBytes, md5sum: md5sum, mimeType: mimeType, isText: isText}
	}

	close(outputCh)
}
