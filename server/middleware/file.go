package middleware

import (
	"cmp"
	"net/http"

	"github.com/gorilla/mux"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// File retrieve the requested file metadata from the metadataBackend and save it in the request context.
func File(ctx *context.Context, next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		// Get upload from context
		upload := ctx.GetUpload()
		if upload == nil {
			ctx.InternalServerError("missing upload from context", nil)
			return
		}

		vars := mux.Vars(req)

		// Get the file name from the url params
		fileName := vars["filename"]
		if fileName == "" {
			ctx.MissingParameter("file name")
			return
		}

		// Get file metadata, short links only have the file name
		var file *common.File
		var err error
		fileID := vars["fileID"]
		if fileID != "" {
			file, err = ctx.GetMetadataBackend().GetFile(fileID)
		} else {
			upload.Files, err = ctx.GetMetadataBackend().GetFiles(upload.ID)
			file = upload.GetFileByName(fileName)
		}
		if err != nil {
			ctx.InternalServerError("unable to get file metadata", err)
			return
		}
		if file == nil || file.UploadID != upload.ID {
			ctx.NotFound("file %s not found", cmp.Or(fileID, fileName))
			return
		}

		// Compare url filename with upload filename
		if file.Name != fileName {
			ctx.InvalidParameter("file name")
			return
		}

		// Save file in the request context
		ctx.SetFile(file)

		next.ServeHTTP(resp, req)
	})
}
