package handlers

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gorilla/mux"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// GetArchive download all file of the upload in a zip archive
func GetArchive(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	log := ctx.GetLogger()

	if !checkDownloadDomain(ctx) {
		return
	}

	// Set CORS headers for cross-origin fetch
	setCORSHeaders(ctx, resp, req)

	// Get upload from context
	upload := ctx.GetUpload()
	if upload == nil {
		panic("missing upload from context")
	}

	if upload.Stream {
		ctx.BadRequest("archive feature is not available in stream mode")
		return
	}

	// Set content type
	resp.Header().Set("Content-Type", "application/zip")

	/* Security headers — always set */
	resp.Header().Set("X-Content-Type-Options", "nosniff")
	resp.Header().Set("X-Frame-Options", "DENY")
	resp.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'none'; frame-ancestors 'none'; sandbox")

	/* Additional header for disabling cache if the upload is OneShot */
	if upload.OneShot {
		resp.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate") // HTTP 1.1
		resp.Header().Set("Pragma", "no-cache")                                   // HTTP 1.0
		resp.Header().Set("Expires", "0")                                         // Proxies
	}

	// Get the file name from the url params
	vars := mux.Vars(req)
	fileName := vars["filename"]
	if fileName == "" {
		ctx.MissingParameter("archive name")
		return
	}

	if len(fileName) > 1024 {
		ctx.InvalidParameter("archive name too long, maximum 1024 characters")
		return
	}

	if !strings.HasSuffix(fileName, ".zip") {
		ctx.InvalidParameter("archive name, missing .zip extension")
		return
	}

	// If "dl" GET params is set
	// -> Set Content-Disposition header
	// -> The client should download file instead of displaying it
	dl := req.URL.Query().Get("dl")
	if dl != "" {
		resp.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, common.SanitizeFilenameForDisposition(fileName)))
	} else {
		resp.Header().Set("Content-Disposition", fmt.Sprintf(`filename="%s"`, common.SanitizeFilenameForDisposition(fileName)))
	}

	// HEAD Request => Do not print file, user just wants http headers
	// GET  Request => Print file content
	if req.Method == "GET" {
		// Get files to archive

		var files []*common.File
		f := func(file *common.File) error {
			// Ignore uploading, missing, removed, one shot already downloaded,...
			if file.Status != common.FileUploaded {
				return nil
			}

			if upload.OneShot {
				// Update file status
				err := ctx.GetMetadataBackend().UpdateFileStatus(file, file.Status, common.FileRemoved)
				if err != nil {
					return fmt.Errorf("unable to update file status : %s", err)
				}
			}

			files = append(files, file)

			return nil
		}

		err := ctx.GetMetadataBackend().ForEachUploadFiles(upload.ID, f)
		if err != nil {
			ctx.InternalServerError("unable to update file status", err)
			return
		}

		if len(files) == 0 {
			ctx.BadRequest("nothing to archive")
			return
		}

		backend := ctx.GetDataBackend()

		// The zip archive is piped directly to http response body without buffering
		archive := zip.NewWriter(resp)

		for i, file := range files {
			fileReader, err := backend.GetFile(file)
			if err != nil {
				if i > 0 {
					abortArchive(ctx, err)
				}
				ctx.InternalServerError("unable to get file from data backend", err)
				return
			}

			method := zip.Deflate // Default: compression enabled
			if !ctx.GetConfig().EnableArchiveCompression {
				method = zip.Store // Disable compression to prevent CPU exhaustion
			}

			header := &zip.FileHeader{
				Name:   file.Name,
				Method: method,
			}

			fileWriter, err := archive.CreateHeader(header)
			if err != nil {
				_ = fileReader.Close()
				abortArchive(ctx, err)
			}

			countDownload(ctx, req, file)

			// File is piped directly to zip archive thus to the http response body without buffering
			_, copyErr := io.Copy(fileWriter, fileReader)

			err = fileReader.Close()
			if err != nil {
				log.Warningf("error while closing zip archive reader : %s", err)
			}

			if copyErr != nil {
				abortArchive(ctx, copyErr)
			}
		}

		err = archive.Close()
		if err != nil {
			log.Warningf("error while closing zip archive : %s", err)
			return
		}
	}
}

// abortArchive cuts the connection, or the client would take the archive for a complete one
func abortArchive(ctx *context.Context, err error) {
	ctx.GetLogger().Warningf("zip archive cut : %s", err)
	panic(http.ErrAbortHandler)
}
