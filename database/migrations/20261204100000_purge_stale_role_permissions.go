package migrations

import (
	"github.com/goravel/framework/facades"
)

// M20261204100000PurgeStaleRolePermissions removes role_permissions rows that inflate every
// Role.Permissions preload.
//
// Saving a role's permissions used to soft-delete the old rows and insert a fresh set. GORM's
// many2many preload ignores deleted_at on join tables, so each save added another full copy of
// the role's permissions to every page that loads roles with permissions (users, roles,
// permissions), until those pages took longer than the request timeout.
//
// Authorisation checks already filter deleted_at, so removing these rows changes no access.
type M20261204100000PurgeStaleRolePermissions struct{}

// Signature returns the unique signature for the migration.
func (r *M20261204100000PurgeStaleRolePermissions) Signature() string {
	return "20261204100000_purge_stale_role_permissions"
}

// Up executes the migration.
func (r *M20261204100000PurgeStaleRolePermissions) Up() error {
	// 1. Drop soft-deleted assignments; they are revoked and only pollute preloads.
	if _, err := facades.Orm().Query().Exec(`DELETE FROM role_permissions WHERE deleted_at IS NOT NULL`); err != nil {
		return err
	}

	// 2. Collapse any remaining duplicate (role, permission) pairs, keeping the newest row.
	// The derived table keeps this valid on MySQL as well as PostgreSQL.
	_, err := facades.Orm().Query().Exec(`
		DELETE FROM role_permissions
		WHERE id NOT IN (
			SELECT keep_id FROM (
				SELECT MAX(id) AS keep_id
				FROM role_permissions
				GROUP BY role_id, permission_id
			) AS keep
		)
	`)
	return err
}

// Down is a no-op: the removed rows were revoked or duplicate assignments.
func (r *M20261204100000PurgeStaleRolePermissions) Down() error {
	return nil
}
