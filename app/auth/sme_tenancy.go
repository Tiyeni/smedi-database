package auth

import (
	"errors"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"smedi-sme-db/app/models"
)

// SmePortalRoleSlug is the role assigned to approved MSME applicants.
const SmePortalRoleSlug = "sme-user"

// ErrSmeAccessDenied is returned when an MSME portal user targets an MSME they are not linked to.
var ErrSmeAccessDenied = errors.New("access denied: you can only access your own MSME")

// IsSmePortalUser reports whether the user is an MSME portal user: they hold the sme-user role
// and no other active role. Such users may only access the MSME(s) linked to their email,
// regardless of the (unscoped) permissions granted to the sme-user role.
func IsSmePortalUser(user *models.User) bool {
	if user == nil || user.IsSuperAdminUser() {
		return false
	}
	hasSmeRole := false
	for _, role := range user.Roles {
		if !role.IsActive {
			continue
		}
		if role.Slug != SmePortalRoleSlug {
			return false
		}
		hasSmeRole = true
	}
	return hasSmeRole
}

// LinkedSmeIDs returns the IDs of the MSMEs the email is linked to, as primary owner or
// additional member. This mirrors SmeService.GetSmeByUserEmail.
func LinkedSmeIDs(email string) []uint {
	if email == "" {
		return nil
	}
	seen := map[uint]bool{}
	var ids []uint
	collect := func(table string) {
		var rows []struct {
			SmeID uint `gorm:"column:sme_id"`
		}
		err := facades.Orm().Query().
			Table(table).
			Select("sme_id").
			Where("email = ?", email).
			Where("deleted_at IS NULL").
			Scan(&rows)
		if err != nil {
			facades.Log().Warning("Failed to resolve linked MSMEs", map[string]interface{}{
				"table": table,
				"error": err.Error(),
			})
			return
		}
		for _, r := range rows {
			if r.SmeID != 0 && !seen[r.SmeID] {
				seen[r.SmeID] = true
				ids = append(ids, r.SmeID)
			}
		}
	}
	collect("primary_business_owner")
	collect("additional_business_members")
	return ids
}

// SmeAccess describes the MSME restriction that applies to the current request.
type SmeAccess struct {
	// Restricted is true for MSME portal users; they may only touch AllowedSmeIDs.
	Restricted    bool
	AllowedSmeIDs map[uint]bool
}

// Allows reports whether the request may access the given MSME.
func (a SmeAccess) Allows(smeID uint) bool {
	return !a.Restricted || a.AllowedSmeIDs[smeID]
}

// GetSmeAccess resolves the MSME restriction for the authenticated user of the request.
// Unauthenticated requests and staff users are unrestricted here; their access is governed by
// the regular permission checks.
func GetSmeAccess(ctx http.Context) SmeAccess {
	user := GetPermissionHelper().GetAuthenticatedUser(ctx)
	if !IsSmePortalUser(user) {
		return SmeAccess{}
	}
	allowed := map[uint]bool{}
	for _, id := range LinkedSmeIDs(user.Email) {
		allowed[id] = true
	}
	return SmeAccess{Restricted: true, AllowedSmeIDs: allowed}
}

// RequireSmeAccess returns ErrSmeAccessDenied if the request may not access the given MSME.
func RequireSmeAccess(ctx http.Context, smeID uint) error {
	if !GetSmeAccess(ctx).Allows(smeID) {
		return ErrSmeAccessDenied
	}
	return nil
}

// RequireNotSmePortalUser returns ErrSmeAccessDenied for MSME portal users. Use it on
// staff-only operations (listing all MSMEs, bulk actions, creating MSMEs, etc.).
func RequireNotSmePortalUser(ctx http.Context) error {
	if IsSmePortalUser(GetPermissionHelper().GetAuthenticatedUser(ctx)) {
		return ErrSmeAccessDenied
	}
	return nil
}

// SmeIDOfResource returns the MSME a resource belongs to, for the MSME-family models.
func SmeIDOfResource(resource interface{}) (uint, bool) {
	switch r := resource.(type) {
	case *models.Sme:
		return r.ID, true
	case models.Sme:
		return r.ID, true
	case *models.PrimaryBusinessOwner:
		return uint(r.SmeID), true
	case models.PrimaryBusinessOwner:
		return uint(r.SmeID), true
	case *models.AdditionalBusinessMember:
		return uint(r.SmeId), true
	case models.AdditionalBusinessMember:
		return uint(r.SmeId), true
	case *models.BusinessFormalisation:
		return uint(r.SmeID), true
	case models.BusinessFormalisation:
		return uint(r.SmeID), true
	case *models.BusinessEmployeeSummary:
		return uint(r.SmeID), true
	case models.BusinessEmployeeSummary:
		return uint(r.SmeID), true
	}
	return 0, false
}

// SmeIDFromData extracts an sme_id value from request data, if present.
func SmeIDFromData(data map[string]interface{}) (uint, bool) {
	raw, ok := data["sme_id"]
	if !ok || raw == nil {
		return 0, false
	}
	switch v := raw.(type) {
	case float64:
		if v < 0 {
			return 0, true
		}
		return uint(v), true
	case int:
		if v < 0 {
			return 0, true
		}
		return uint(v), true
	case int64:
		if v < 0 {
			return 0, true
		}
		return uint(v), true
	case uint:
		return v, true
	case uint64:
		return uint(v), true
	}
	// Present but not numeric: treat as an invalid (unowned) MSME.
	return 0, true
}

// CheckSmeTenancy enforces MSME ownership for MSME portal users inside a CRUD auth checker.
// For restricted users:
//   - actions on a specific resource require the resource's MSME to be linked to the user;
//   - "create" without a resource is allowed here, and callers must validate the sme_id in the
//     submitted data (see RequireSmeAccessForData);
//   - "view" without a resource is allowed here, and callers must check the target MSME
//     themselves (see RequireSmeAccess) — used by the /smes/{id}/... sub-resource handlers;
//   - every other action without a resource (listing, search, bulk operations) is denied.
func CheckSmeTenancy(ctx http.Context, action string, resource interface{}) error {
	access := GetSmeAccess(ctx)
	if !access.Restricted {
		return nil
	}
	if resource != nil {
		smeID, ok := SmeIDOfResource(resource)
		if !ok || !access.Allows(smeID) {
			return ErrSmeAccessDenied
		}
		return nil
	}
	if action == "create" || action == "view" {
		return nil
	}
	return ErrSmeAccessDenied
}

// RequireSmeAccessForData validates the sme_id in create/update data for MSME portal users.
// When requireSmeID is true, restricted users must supply an sme_id.
func RequireSmeAccessForData(ctx http.Context, data map[string]interface{}, requireSmeID bool) error {
	access := GetSmeAccess(ctx)
	if !access.Restricted {
		return nil
	}
	smeID, present := SmeIDFromData(data)
	if !present {
		if requireSmeID {
			return ErrSmeAccessDenied
		}
		return nil
	}
	if !access.Allows(smeID) {
		return ErrSmeAccessDenied
	}
	return nil
}
