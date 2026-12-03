package config

import (
	"github.com/goravel/framework/facades"
)

func init() {
	config := facades.Config()
	config.Add("auth", map[string]any{
		// Authentication Defaults
		//
		// This option controls the default authentication "guard"
		// reset options for your application. You may change these defaults
		// as required, but they're a perfect start for most applications.
		"defaults": map[string]any{
			"guard": "user",
		},

		// Authentication Guards
		//
		// Next, you may define every authentication guard for your application.
		// Of course, a great default configuration has been defined for you
		// here which uses session storage and the Eloquent user provider.
		//
		// All authentication drivers have a user provider. This defines how the
		// users are actually retrieved out of your database or other storage
		// mechanisms used by this application to persist your user's data.
		//
		// Supported: "jwt"
		"guards": map[string]any{
			"user": map[string]any{
				"driver":   "jwt",
				"provider": "user",
			},
		},

		// Supported: "orm"
		"providers": map[string]any{
			"user": map[string]any{
				"driver": "orm",
			},
		},

		// Two-Factor Authentication Settings
		//
		// When require_2fa is true, users accessing permission-protected resources
		// must have 2FA enabled. This applies to all RequirePermission,
		// RequireServicePermission, RequireScopedPermission, RequireRole, and
		// RequireResourceAccess calls.
		//
		// Users without 2FA will receive a "2FA required" error and should be
		// redirected to set up 2FA before accessing protected resources.
		"require_2fa": config.Env("AUTH_REQUIRE_2FA", false),

		// Rate limits (requests per minute per client IP) for login and 2FA verification.
		// 0 means "use the built-in default" (10 for login, 5 for 2FA; relaxed when APP_ENV=testing).
		"login_rate_limit":      config.Env("AUTH_LOGIN_RATE_LIMIT", 0),
		"two_factor_rate_limit": config.Env("AUTH_2FA_RATE_LIMIT", 0),

		// Failed 2FA codes allowed per pending login before the user must log in again.
		"two_factor_max_attempts": config.Env("AUTH_2FA_MAX_ATTEMPTS", 5),
	})
}
