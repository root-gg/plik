package context

import (
	"fmt"
	"log"
	"net/http"
	"runtime/debug"

	"github.com/root-gg/plik/server/common"
)

var internalServerError = "internal server error"

// InternalServerError is a helper to generate http.StatusInternalServerError responses
func (ctx *Context) InternalServerError(message string, err error) {
	ctx.Fail(message, err, http.StatusInternalServerError)
}

// BadRequest is a helper to generate http.BadRequest responses
func (ctx *Context) BadRequest(message string, params ...any) {
	message = fmt.Sprintf(message, params...)
	ctx.Fail(message, nil, http.StatusBadRequest)
}

// NotFound is a helper to generate http.NotFound responses
func (ctx *Context) NotFound(message string, params ...any) {
	message = fmt.Sprintf(message, params...)
	ctx.Fail(message, nil, http.StatusNotFound)
}

// Forbidden is a helper to generate http.Forbidden responses
func (ctx *Context) Forbidden(message string, params ...any) {
	message = fmt.Sprintf(message, params...)
	ctx.Fail(message, nil, http.StatusForbidden)
}

// NotAcceptable is a helper to generate http.StatusNotAcceptable responses
func (ctx *Context) NotAcceptable(message string, params ...any) {
	message = fmt.Sprintf(message, params...)
	ctx.Fail(message, nil, http.StatusNotAcceptable)
}

// Unauthorized is a helper to generate http.Unauthorized responses
func (ctx *Context) Unauthorized(message string, params ...any) {
	message = fmt.Sprintf(message, params...)
	ctx.Fail(message, nil, http.StatusUnauthorized)
}

// MissingParameter is a helper to generate http.BadRequest responses
func (ctx *Context) MissingParameter(message string, params ...any) {
	message = fmt.Sprintf(message, params...)
	ctx.BadRequest(fmt.Sprintf("missing %s", message))
}

// InvalidParameter is a helper to generate http.BadRequest responses
func (ctx *Context) InvalidParameter(message string, params ...any) {
	message = fmt.Sprintf(message, params...)
	ctx.BadRequest(fmt.Sprintf("invalid %s", message))
}

// Recover is a helper to generate http.InternalServerError responses if a panic occurs
func (ctx *Context) Recover() {
	if err := recover(); err != nil {
		if err == http.ErrAbortHandler {
			// Let net/http cut the connection
			panic(err)
		}
		ctx.InternalServerError("panic", fmt.Errorf("%v", err))
		debug.PrintStack()
	}
}

// Error answers with the status of a common.HTTPError, or 500 for the other errors
func (ctx *Context) Error(err error) {
	if httpError, ok := err.(*common.HTTPError); ok {
		ctx.Fail(httpError.Message, httpError.Err, httpError.StatusCode)
	} else {
		ctx.InternalServerError("unexpected error", err)
	}
}

// Fail is a helper to generate http error responses
//
// Server errors are always logged, users only get their details in DEBUG mode.
func (ctx *Context) Fail(message string, err error, status int) {

	// Snapshot all we need
	ctx.mu.Lock()
	logger := ctx.logger
	config := ctx.config
	req := ctx.req
	resp := ctx.resp
	ctx.mu.Unlock()

	// Generate log message
	logMessage := fmt.Sprintf("%s -- %d", message, status)
	if err != nil {
		logMessage = fmt.Sprintf("%s -- %v -- %d", message, err, status)
	}

	// Log message
	if logger != nil {
		if err != nil || status >= http.StatusInternalServerError {
			logger.Critical(logMessage)
		} else {
			if ctx.GetConfig().Debug {
				logger.Debug(logMessage)
			}
		}
	} else {
		log.Println(logMessage)
	}

	if status >= http.StatusInternalServerError {
		if config == nil || !config.Debug {
			message = internalServerError
		} else if err != nil {
			message = fmt.Sprintf("%s : %s", message, err)
		}
	}

	if req != nil && resp != nil {
		http.Error(resp, message, status)
	}
}
