package handlers

import (
	"net/http"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// CreateShortLink gives a short link to an existing upload, its long link still works
func CreateShortLink(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	config := ctx.GetConfig()

	upload := ctx.GetUpload()
	if upload == nil {
		panic("missing upload from context")
	}

	if !upload.IsAdmin {
		ctx.Forbidden("you are not allowed to change this upload")
		return
	}

	if upload.ShortID == nil {
		if config.FeatureShortLink == common.FeatureDisabled {
			ctx.BadRequest("short links are disabled")
			return
		}

		upload.ShortID = new(common.GenerateShortID(config.ShortLinkLength))
		err := ctx.GetMetadataBackend().SetUploadShortID(upload)
		if err != nil {
			ctx.InternalServerError("unable to save the short link", err)
			return
		}
	}

	GetUpload(ctx, resp, req)
}
