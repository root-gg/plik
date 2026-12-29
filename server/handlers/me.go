package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

// PatchMe partially updates the authenticated user's self-editable fields.
// Only fields present in the JSON body are updated — absent fields are untouched.
// Admin-only fields (IsAdmin, MaxFileSize, MaxUserSize, MaxTTL) cannot be set via this endpoint.
func PatchMe(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	user := ctx.GetUser()

	// Read request body
	defer func() { _ = req.Body.Close() }()
	body, err := io.ReadAll(req.Body)
	if err != nil {
		ctx.BadRequest("unable to read request body : %s", err)
		return
	}

	if len(body) == 0 {
		ctx.BadRequest("missing request body")
		return
	}

	// Parse as map to detect which fields were provided
	var patch map[string]json.RawMessage
	if err := json.Unmarshal(body, &patch); err != nil {
		ctx.BadRequest("unable to deserialize request body : %s", err)
		return
	}

	// Apply only provided self-editable fields
	if raw, ok := patch["theme"]; ok {
		if err := json.Unmarshal(raw, &user.Theme); err != nil {
			ctx.BadRequest("invalid theme value : %s", err)
			return
		}
	}
	if raw, ok := patch["language"]; ok {
		if err := json.Unmarshal(raw, &user.Language); err != nil {
			ctx.BadRequest("invalid language value : %s", err)
			return
		}
	}
	if raw, ok := patch["name"]; ok {
		if err := json.Unmarshal(raw, &user.Name); err != nil {
			ctx.BadRequest("invalid name value : %s", err)
			return
		}
	}
	if raw, ok := patch["email"]; ok {
		if err := json.Unmarshal(raw, &user.Email); err != nil {
			ctx.BadRequest("invalid email value : %s", err)
			return
		}
	}

	if err := ctx.GetMetadataBackend().UpdateUserProfile(user); err != nil {
		ctx.InternalServerError("unable to update user", err)
		return
	}

	common.WriteJSONResponse(resp, user)
}

// UserInfo return user information ( name / email / ... )
func UserInfo(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	common.WriteJSONResponse(resp, ctx.GetUser())
}

// GetUserTokens return user tokens
func GetUserTokens(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {

	// Check feature flag
	if ctx.GetConfig().FeatureApiTokens == common.FeatureDisabled {
		ctx.BadRequest("API tokens are disabled")
		return
	}

	// Get user tokens
	tokens, cursor, err := ctx.GetMetadataBackend().GetTokens(ctx.GetUser().ID, ctx.GetPagingQuery())
	if err != nil {
		ctx.InternalServerError("unable to get user tokens", err)
		return
	}

	pagingResponse := common.NewPagingResponse(tokens, cursor)
	common.WriteJSONResponse(resp, pagingResponse)
}

// GetUserUploads get user uploads
func GetUserUploads(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	tokenStr, err := getTokenFilter(req)
	if err != nil {
		ctx.Error(err)
		return
	}

	filters := parseBadgeFilters(req)
	filters.User = ctx.GetUser().ID
	filters.Token = tokenStr

	writeUploads(ctx, resp, req, filters)
}

// RemoveUserUploads delete all user uploads
func RemoveUserUploads(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	tokenStr, err := getTokenFilter(req)
	if err != nil {
		ctx.Error(err)
		return
	}

	removed, err := ctx.GetMetadataBackend().RemoveUserUploads(ctx.GetUser().ID, tokenStr)
	if err != nil {
		ctx.InternalServerError("unable to remove user uploads", err)
		return
	}

	_, _ = resp.Write(fmt.Appendf(nil, "%d uploads removed", removed))
}

// GetUserStatistics return the user statistics
func GetUserStatistics(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	tokenStr, err := getTokenFilter(req)
	if err != nil {
		ctx.Error(err)
		return
	}

	var tokenPtr *string
	if tokenStr != "" {
		tokenPtr = &tokenStr
	}

	// Get user statistics
	stats, err := ctx.GetMetadataBackend().GetUserStatistics(ctx.GetUser().ID, tokenPtr)
	if err != nil {
		ctx.InternalServerError("unable to get user statistics", err)
		return
	}

	common.WriteJSONResponse(resp, stats)
}

// DeleteAccount remove a user account
func DeleteAccount(ctx *context.Context, resp http.ResponseWriter, req *http.Request) {
	// Users can also delete their own account with DELETE /user/{userID}
	if !ctx.IsAdmin() && ctx.GetConfig().FeatureDeleteAccount == common.FeatureDisabled {
		ctx.BadRequest("delete account is not enabled")
		return
	}

	_, err := ctx.GetMetadataBackend().DeleteUser(ctx.GetUser().ID)
	if err != nil {
		ctx.InternalServerError("unable to delete user account", err)
		return
	}

	_, _ = resp.Write([]byte("ok"))
}

// uuidRe matches a UUID v4 string (8-4-4-4-12 hex).
var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// isValidTokenFormat checks if a token string is a valid token format.
// Accepts both legacy UUIDv4 tokens and new prefixed opaque tokens (plik_...).
// For prefixed tokens, the CRC32 checksum is verified to catch typos early.
func isValidTokenFormat(token string) bool {
	if uuidRe.MatchString(token) {
		return true
	}
	return common.ValidateTokenChecksum(token)
}

// getTokenFilter returns the "token" query parameter, empty if there is none.
// The token doesn't need to exist: the uploads of a revoked token can still be listed.
func getTokenFilter(req *http.Request) (tokenStr string, err error) {
	tokenStr = req.URL.Query().Get("token")
	if tokenStr != "" && !isValidTokenFormat(tokenStr) {
		return "", common.NewHTTPError("invalid token format", nil, http.StatusBadRequest)
	}
	return tokenStr, nil
}
