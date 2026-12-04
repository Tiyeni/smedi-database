package migrations

import (
	"github.com/goravel/framework/facades"
)

// M20261204100100RepairUserRoleAssignments leaves user_roles holding only current assignments.
//
// Two bugs left stale rows behind:
//   - Changing a user's role deactivated the old row (is_active = false) and removing a role
//     soft-deleted it. User.Roles is a GORM many2many relation, and GORM ignores is_active and
//     deleted_at on join tables, so users kept the permissions of every role they ever held.
//   - rbac:setup, which runs on every deploy, re-assigned every non-ADMIN user to "member". For
//     approved MSME applicants this deactivated their sme-user role. Because of the first bug they
//     then held both roles, which also switched off the MSME tenancy guard for them.
//
// The application now hard-deletes replaced/removed assignments; this migration repairs the data.
// Subqueries are wrapped in derived tables so the statements also run on MySQL.
type M20261204100100RepairUserRoleAssignments struct{}

// Signature returns the unique signature for the migration.
func (r *M20261204100100RepairUserRoleAssignments) Signature() string {
	return "20261204100100_repair_user_role_assignments"
}

// Up executes the migration.
func (r *M20261204100100RepairUserRoleAssignments) Up() error {
	statements := []string{
		// 1. Restore MSME users that rbac:setup demoted: their active role is member and they
		//    still have a (deactivated) sme-user assignment.
		`UPDATE user_roles SET is_active = true WHERE id IN (
			SELECT id FROM (
				SELECT ur.id
				FROM user_roles ur
				JOIN roles r ON r.id = ur.role_id
				JOIN users u ON u.id = ur.user_id
				WHERE r.slug = 'sme-user'
				  AND ur.is_active = false
				  AND ur.deleted_at IS NULL
				  AND u.is_super_admin = false
				  AND EXISTS (
					SELECT 1 FROM user_roles m
					JOIN roles mr ON mr.id = m.role_id
					WHERE m.user_id = ur.user_id
					  AND mr.slug = 'member'
					  AND m.is_active = true
					  AND m.deleted_at IS NULL
				  )
			) AS demoted
		)`,

		// 2. ...and drop the member assignment those users were given instead.
		`UPDATE user_roles SET is_active = false WHERE id IN (
			SELECT id FROM (
				SELECT m.id
				FROM user_roles m
				JOIN roles mr ON mr.id = m.role_id
				WHERE mr.slug = 'member'
				  AND m.is_active = true
				  AND m.deleted_at IS NULL
				  AND EXISTS (
					SELECT 1 FROM user_roles s
					JOIN roles sr ON sr.id = s.role_id
					WHERE s.user_id = m.user_id
					  AND sr.slug = 'sme-user'
					  AND s.is_active = true
					  AND s.deleted_at IS NULL
				  )
			) AS replaced
		)`,

		// 3. Users whose assignments are all deactivated currently still get those roles through
		//    the preload. Keep their most recent one active rather than leaving them with none.
		`UPDATE user_roles SET is_active = true WHERE id IN (
			SELECT id FROM (
				SELECT MAX(id) AS id
				FROM user_roles
				WHERE deleted_at IS NULL
				GROUP BY user_id
				HAVING SUM(CASE WHEN is_active THEN 1 ELSE 0 END) = 0
			) AS latest
		)`,

		// 4. Remove every assignment that is no longer current.
		`DELETE FROM user_roles WHERE is_active = false OR deleted_at IS NOT NULL`,
	}

	for _, statement := range statements {
		if _, err := facades.Orm().Query().Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

// Down is a no-op: the removed rows were superseded assignments.
func (r *M20261204100100RepairUserRoleAssignments) Down() error {
	return nil
}
