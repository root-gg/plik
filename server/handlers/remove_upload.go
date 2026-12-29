package handlers

import (
	"net/http"

	"github.com/root-gg/plik/server/context"
)

// RemoveUpload remove an upload and all associated files
func RemoveUpload(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	// Get upload from context
	upload := ctx.GetUpload()
	if upload == nil {
		ctx.InternalServerError("missing upload from context", nil)
		return
	}

	// Check authorization
	if !upload.Removable && !upload.IsAdmin {
		ctx.Forbidden("you are not allowed to remove this upload")
		return
	}

	err := ctx.GetMetadataBackend().RemoveUpload(upload.ID)
	if err != nil {
		ctx.InternalServerError("unable to delete upload", err)
		return
	}

	if upload.Stream {
		// Release the senders that wait for a download
		err = ctx.GetMetadataBackend().ForEachUploadFiles(upload.ID, ctx.GetStreamBackend().RemoveFile)
		if err != nil {
			ctx.GetLogger().Warningf("unable to release the streams of upload %s : %s", upload.ID, err)
		}
	}

	_, _ = resp.Write([]byte("ok"))
}
