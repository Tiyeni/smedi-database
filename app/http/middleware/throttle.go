package middleware

import (
	contractshttp "github.com/goravel/framework/contracts/http"
	frameworkmiddleware "github.com/goravel/framework/http/middleware"
)

// Rate limiter names. The limiters themselves are registered in
// RouteServiceProvider.configureRateLimiting.
const (
	RateLimitLogin     = "login"
	RateLimitTwoFactor = "two_factor"
)

// ThrottleLogin limits password login attempts per client IP.
func ThrottleLogin() contractshttp.Middleware {
	return frameworkmiddleware.Throttle(RateLimitLogin)
}

// ThrottleTwoFactor limits 2FA code verification attempts per client IP.
func ThrottleTwoFactor() contractshttp.Middleware {
	return frameworkmiddleware.Throttle(RateLimitTwoFactor)
}
