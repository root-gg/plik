package middleware

import (
	"fmt"
	"net"
	"net/http"
	"strings"

	"github.com/root-gg/plik/server/context"
)

// SourceIP extract the source IP address from the request and save it to the request context
func SourceIP(ctx *context.Context, next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		log := ctx.GetLogger()
		config := ctx.GetConfig()

		var sourceIPstr string
		if header := strings.Join(req.Header.Values(config.SourceIPHeader), ","); header != "" {
			// Behind a reverse proxy, use the last address of the header: the one added by the proxy.
			// The client can forge the others.
			sourceIPstr = strings.TrimSpace(header[strings.LastIndex(header, ",")+1:])
		} else {
			var err error
			sourceIPstr, _, err = net.SplitHostPort(req.RemoteAddr)
			if err != nil {
				ctx.InternalServerError("unable to parse source IP address", err)
				return
			}
			// remvoes zone part in case of "host%zone"
			sourceIPstr, _, _ = strings.Cut(sourceIPstr, "%")
		}

		// Parse source IP address
		sourceIP := net.ParseIP(sourceIPstr)
		if sourceIP == nil {
			ctx.InvalidParameter("IP address")
			return
		}

		// Save source IP address in the context
		ctx.SetSourceIP(sourceIP)

		// Update request logger prefix
		prefix := fmt.Sprintf("%s[%s]", log.Prefix, sourceIP.String())
		log.SetPrefix(prefix)

		next.ServeHTTP(resp, req)
	})
}
