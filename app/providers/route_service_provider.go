package providers

import (
	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/http/limit"

	"smedi-sme-db/app/http"
	"smedi-sme-db/app/http/middleware"
	"smedi-sme-db/routes"
)

type RouteServiceProvider struct {
}

func (receiver *RouteServiceProvider) Register(app foundation.Application) {
}

func (receiver *RouteServiceProvider) Boot(app foundation.Application) {
	// Add HTTP middleware
	facades.Route().GlobalMiddleware(http.Kernel{}.Middleware()...)

	receiver.configureRateLimiting()

	// Add routes
	routes.Web()

	// API routes will be prefixed with /api
	facades.Route().Prefix("api").Group(func(apiRouter route.Router) {
		routes.Api(apiRouter)
	})
}

func (receiver *RouteServiceProvider) configureRateLimiting() {
	loginLimit := rateLimitFromConfig("auth.login_rate_limit", 10)
	twoFactorLimit := rateLimitFromConfig("auth.two_factor_rate_limit", 5)

	tooMany := func(ctx contractshttp.Context) {
		ctx.Request().AbortWithStatusJson(contractshttp.StatusTooManyRequests, contractshttp.Json{
			"success": false,
			"message": "Too many attempts. Please wait a minute and try again.",
		})
	}

	facades.RateLimiter().For(middleware.RateLimitLogin, func(ctx contractshttp.Context) contractshttp.Limit {
		return limit.PerMinute(loginLimit).By("login:" + ctx.Request().Ip()).Response(tooMany)
	})
	facades.RateLimiter().For(middleware.RateLimitTwoFactor, func(ctx contractshttp.Context) contractshttp.Limit {
		return limit.PerMinute(twoFactorLimit).By("2fa:" + ctx.Request().Ip()).Response(tooMany)
	})
}

// rateLimitFromConfig reads a per-minute limit, falling back to def (or a relaxed limit in tests,
// where every request comes from the same IP).
func rateLimitFromConfig(key string, def int) int {
	if value := facades.Config().GetInt(key, 0); value > 0 {
		return value
	}
	if facades.Config().GetString("app.env") == "testing" {
		return 10000
	}
	return def
}
