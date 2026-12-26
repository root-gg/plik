package middleware

import (
	"github.com/gorilla/mux"
	"net/http"
	"net/http/httputil"
	"strings"
	"time"

	"github.com/root-gg/plik/server/context"
)

// statusCodeResponseWriter is a responseWriter that keeps track of the response status code
type statusCodeResponseWriter struct {
	http.ResponseWriter
	statusCode int
}

// newStatusCodeResponseWriter wraps a http.ResponseWriter in a statusCodeResponseWriter
func newStatusCodeResponseWriter(resp http.ResponseWriter) *statusCodeResponseWriter {
	return &statusCodeResponseWriter{resp, http.StatusOK}
}

// WriteHeader implement the ResponseWriter interface
func (resp *statusCodeResponseWriter) WriteHeader(code int) {
	resp.statusCode = code
	resp.ResponseWriter.WriteHeader(code)
}

// Log the http request
func Log(ctx *context.Context, next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		start := time.Now()

		// Create a response writer that keep track of the response status code
		statusCodeResponseWriter := newStatusCodeResponseWriter(resp)
		ctx.SetResp(statusCodeResponseWriter)

		// Deferred : a download that is cut panics with http.ErrAbortHandler
		defer logRequest(ctx, statusCodeResponseWriter, req, start)

		// Serve the request
		next.ServeHTTP(statusCodeResponseWriter, req)
	})
}

// logRequest log a request once it has been served, and update the HTTP metrics
func logRequest(ctx *context.Context, resp *statusCodeResponseWriter, req *http.Request, start time.Time) {
	log := ctx.GetLogger()

	// Get the response status code
	statusCode := resp.statusCode
	statusCodeString := http.StatusText(statusCode)

	// Get the time elapsed since the request has been received
	elapsed := time.Since(start)

	// Log the request and response status and duration
	// Without the tokens, which can be in the query or in the path (/me/token/{token})
	path, _, _ := strings.Cut(req.RequestURI, "?")
	if token := mux.Vars(req)["token"]; token != "" {
		path = strings.Replace(path, token, "...", 1)
	}
	log.Infof("%v %v [%v %v] (%v)", req.Method, path, statusCode, statusCodeString, elapsed)

	// Update HTTP metrics
	route := mux.CurrentRoute(req)
	if route != nil {
		path, err := route.GetPathTemplate()
		if err == nil {
			ctx.GetMetrics().UpdateHTTPMetrics(req.Method, path, resp.statusCode, elapsed)
		}
	}

	if ctx.GetConfig().DebugRequests {
		// Don't dump request body for file upload
		dumpBody := true
		if (strings.HasPrefix(req.URL.Path, "/file") ||
			strings.HasPrefix(req.URL.Path, "/stream")) &&
			req.Method == "POST" {
			dumpBody = false
		}

		// Dump the full http request
		dump, err := httputil.DumpRequest(req, dumpBody)
		if err == nil {
			log.Debug(string(dump))
		} else {
			log.Warningf("Unable to dump HTTP request : %s", err)
		}
	}
}
