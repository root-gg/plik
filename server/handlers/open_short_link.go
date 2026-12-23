package handlers

import (
	"fmt"
	"net/http"

	"github.com/gorilla/mux"

	"github.com/root-gg/plik/server/context"
)

// OpenShortLink redirects the short link of an upload to its page
func OpenShortLink(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	shortID := mux.Vars(req)["shortID"]

	upload, err := ctx.GetMetadataBackend().GetUploadByShortID(shortID)
	if err != nil {
		ctx.InternalServerError("unable to get upload metadata", err)
		return
	}

	uploadID := shortID // Unknown short link: the page says that the upload is not found
	if upload != nil {
		uploadID = upload.ID
	}

	http.Redirect(resp, req, fmt.Sprintf("%s/#/?id=%s", ctx.GetConfig().Path, uploadID), http.StatusFound)
}
