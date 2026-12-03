package middleware

import (
	contractshttp "github.com/goravel/framework/contracts/http"
	"smedi-sme-db/app/auth"
)

// StaffOnly keeps MSME portal users (sme-user role only) out of staff pages such as the admin
// lists and the dashboard, which are built server-side from every MSME's data. They are sent
// to their portal instead. Must run after JwtAuth.
func StaffOnly() contractshttp.Middleware {
	return func(ctx contractshttp.Context) {
		user := auth.GetPermissionHelper().GetAuthenticatedUser(ctx)
		if !auth.IsSmePortalUser(user) {
			ctx.Request().Next()
			return
		}

		if ctx.Request().Header("X-Inertia", "") == "true" {
			ctx.Response().Header("X-Inertia-Location", "/portal")
			ctx.Request().AbortWithStatus(contractshttp.StatusConflict)
			return
		}
		ctx.Response().Header("Location", "/portal")
		ctx.Request().AbortWithStatus(contractshttp.StatusFound)
	}
}
