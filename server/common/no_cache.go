package common

import "net/http"

// NoCache wraps an http.Handler to make browsers and CDNs check that a file is up to date before using their copy.
func NoCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}
