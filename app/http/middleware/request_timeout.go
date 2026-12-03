package middleware

import (
	"time"

	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	ginhttp "github.com/goravel/gin"
)

// streamingPaths are long-lived responses that must not be cut off by the request timeout.
var streamingPaths = map[string]bool{
	"/api/sse/stream": true,
}

// RequestTimeout applies the configured handler timeout (http.handler_timeout, seconds) to
// every request except streaming endpoints. It replaces the framework's global timeout, which
// cancelled Server-Sent Events streams after a few seconds and caused reconnect storms.
func RequestTimeout() contractshttp.Middleware {
	seconds := facades.Config().GetInt("http.handler_timeout", 3)
	if seconds <= 0 {
		return func(ctx contractshttp.Context) {
			ctx.Request().Next()
		}
	}

	withTimeout := ginhttp.Timeout(time.Duration(seconds) * time.Second)
	return func(ctx contractshttp.Context) {
		if streamingPaths[ctx.Request().Path()] {
			ctx.Request().Next()
			return
		}
		withTimeout(ctx)
	}
}
