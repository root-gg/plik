package handlers

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// GetFile download a file
func GetFile(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	log := ctx.GetLogger()

	if !checkDownloadDomain(ctx) {
		return
	}

	// Set CORS headers for cross-origin file viewer / E2EE decrypt fetch
	setCORSHeaders(ctx, resp, req)

	// Get upload from context
	upload := ctx.GetUpload()
	if upload == nil {
		panic("missing upload from context")
	}

	// A browser can only decrypt the file on the download page
	if upload.E2EE != "" && !ctx.GetConfig().NoWebInterface && common.IsBrowserNavigation(req) {
		http.Redirect(resp, req, ctx.GetConfig().Path+upload.GetURLPath(), http.StatusTemporaryRedirect)
		return
	}

	// Get file from context
	file := ctx.GetFile()
	if file == nil {
		panic("missing file from context")
	}

	// The webhook and the sender can read a file that waits for the answer: it doesn't count as a download
	isProcessing := file.Status == common.FileProcessing && upload.IsAdmin

	// File status check
	if upload.Stream {
		if file.Status != common.FileUploading {
			ctx.NotFound("file %s (%s) is not available : %s", file.Name, file.ID, file.Status)
			return
		}
	} else {
		if file.Status != common.FileUploaded && !isProcessing {
			ctx.NotFound("file %s (%s) is not available : %s", file.Name, file.ID, file.Status)
			return
		}
	}

	// Neutralize content types that could execute code in the browser
	// Force download as binary to prevent XSS via inline scripts, SVG onload handlers, etc.
	if file.Type == "" ||
		strings.Contains(file.Type, "html") ||
		strings.Contains(file.Type, "svg") ||
		strings.Contains(file.Type, "xml") ||
		strings.Contains(file.Type, "javascript") ||
		strings.Contains(file.Type, "flash") ||
		strings.Contains(file.Type, "pdf") {
		file.Type = "application/octet-stream"
	}

	// For E2EE uploads, always serve as binary data — content-type detection
	// on encrypted bytes is meaningless
	if upload.E2EE != "" {
		file.Type = "application/octet-stream"
	}

	// Set content type and print file
	resp.Header().Set("Content-Type", file.Type)

	/* Security headers — always set */
	resp.Header().Set("X-Content-Type-Options", "nosniff")
	resp.Header().Set("X-Frame-Options", "DENY")
	resp.Header().Set("Content-Security-Policy", "default-src 'none'; media-src 'self'; form-action 'none'; frame-ancestors 'none'; sandbox")

	/* Additional header for disabling cache if the upload is OneShot */
	if upload.OneShot || upload.Stream { // If this is a one shot or stream upload we have to ensure it's downloaded only once.
		resp.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate") // HTTP 1.1
		resp.Header().Set("Pragma", "no-cache")                                   // HTTP 1.0
		resp.Header().Set("Expires", "0")                                         // Proxies
	}

	// If "dl" GET params is set
	// -> Set Content-Disposition header
	// -> The client should download file instead of displaying it
	dl := req.URL.Query().Get("dl")
	if dl != "" {
		resp.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, common.SanitizeFilenameForDisposition(file.Name)))
	} else {
		resp.Header().Set("Content-Disposition", fmt.Sprintf(`filename="%s"`, common.SanitizeFilenameForDisposition(file.Name)))
	}

	// HEAD Request => Do not print file, user just wants http headers
	// GET  Request => Print file content
	if !upload.Stream && (!upload.OneShot || isProcessing) {
		backend := ctx.GetDataBackend()
		fileReader, err := backend.GetFile(file)
		if err != nil {
			ctx.InternalServerError("unable to get file from data backend", err)
			return
		}
		defer func() { _ = fileReader.Close() }()

		if !isProcessing {
			countDownload(ctx, req, file)
		}
		http.ServeContent(resp, req, file.Name, time.Time{}, fileReader)
	} else {
		// Set content length otherwise handled by http.ServeContent
		if file.Size > 0 && !upload.Stream {
			resp.Header().Set("Content-Length", strconv.FormatInt(file.Size, 10))
		}

		if req.Method == "GET" {
			fileReader, err := getUploadBackend(ctx, upload).GetFile(file)
			if err != nil {
				ctx.InternalServerError("unable to get file from data backend", err)
				return
			}
			defer func() { _ = fileReader.Close() }()

			// The status of a stream is updated by the add_file handler
			if upload.OneShot && !upload.Stream {
				err = ctx.GetMetadataBackend().UpdateFileStatus(file, file.Status, common.FileRemoved)
				if err != nil {
					ctx.InternalServerError("unable to update file status", err)
					return
				}

				defer func() {
					err := deleteFile(ctx, file)
					if err != nil {
						log.Warningf("%s", err.Error())
					}
				}()
			}

			countDownload(ctx, req, file)

			// File is piped directly to http response body without buffering
			_, err = io.Copy(resp, fileReader)
			if err != nil {
				log.Warningf("error while copying file to response : %s", err)
				// Cut the connection, or the client would take the file for a complete one
				panic(http.ErrAbortHandler)
			}
		}
	}
}
