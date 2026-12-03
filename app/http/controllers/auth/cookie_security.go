package auth

import (
	"strings"

	"github.com/goravel/framework/contracts/http"
)

// isSecureRequest reports whether the request reached us over HTTPS, either directly or via a
// TLS-terminating proxy (ingress). Auth cookies are marked Secure in that case so they are
// never sent over plain HTTP.
func isSecureRequest(ctx http.Context) bool {
	if req := ctx.Request().Origin(); req != nil && req.TLS != nil {
		return true
	}
	return strings.EqualFold(ctx.Request().Header("X-Forwarded-Proto", ""), "https")
}
