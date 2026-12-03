package unit

import (
	"testing"

	"github.com/goravel/framework/database/orm"
	"github.com/stretchr/testify/assert"
	"smedi-sme-db/app/auth"
	"smedi-sme-db/app/models"
)

func userWithRoles(roles ...models.Role) *models.User {
	return &models.User{Roles: roles}
}

func TestIsSmePortalUser(t *testing.T) {
	smeRole := models.Role{Slug: "sme-user", IsActive: true}
	adminRole := models.Role{Slug: "admin", IsActive: true}
	inactiveAdmin := models.Role{Slug: "admin", IsActive: false}

	assert.False(t, auth.IsSmePortalUser(nil))
	assert.False(t, auth.IsSmePortalUser(userWithRoles()), "no roles")
	assert.True(t, auth.IsSmePortalUser(userWithRoles(smeRole)))
	assert.True(t, auth.IsSmePortalUser(userWithRoles(smeRole, inactiveAdmin)), "inactive extra role is ignored")
	assert.False(t, auth.IsSmePortalUser(userWithRoles(smeRole, adminRole)), "staff with sme-user role is not restricted")
	assert.False(t, auth.IsSmePortalUser(userWithRoles(adminRole)))

	superAdmin := userWithRoles(smeRole)
	superAdmin.IsSuperAdmin = true
	assert.False(t, auth.IsSmePortalUser(superAdmin))
}

func TestSmeIDOfResource(t *testing.T) {
	sme := &models.Sme{}
	sme.Model = orm.Model{ID: 7}
	id, ok := auth.SmeIDOfResource(sme)
	assert.True(t, ok)
	assert.Equal(t, uint(7), id)

	id, ok = auth.SmeIDOfResource(&models.AdditionalBusinessMember{SmeId: 3})
	assert.True(t, ok)
	assert.Equal(t, uint(3), id)

	id, ok = auth.SmeIDOfResource(&models.PrimaryBusinessOwner{SmeID: 4})
	assert.True(t, ok)
	assert.Equal(t, uint(4), id)

	id, ok = auth.SmeIDOfResource(&models.BusinessFormalisation{SmeID: 5})
	assert.True(t, ok)
	assert.Equal(t, uint(5), id)

	_, ok = auth.SmeIDOfResource(&models.Book{})
	assert.False(t, ok)
}

func TestSmeIDFromData(t *testing.T) {
	_, present := auth.SmeIDFromData(map[string]interface{}{})
	assert.False(t, present)

	id, present := auth.SmeIDFromData(map[string]interface{}{"sme_id": float64(9)})
	assert.True(t, present)
	assert.Equal(t, uint(9), id)

	id, present = auth.SmeIDFromData(map[string]interface{}{"sme_id": "9"})
	assert.True(t, present, "non-numeric sme_id counts as present")
	assert.Equal(t, uint(0), id, "and resolves to an MSME no one owns")

	id, present = auth.SmeIDFromData(map[string]interface{}{"sme_id": float64(-1)})
	assert.True(t, present)
	assert.Equal(t, uint(0), id)
}

func TestSmeAccessAllows(t *testing.T) {
	assert.True(t, auth.SmeAccess{}.Allows(42), "unrestricted")
	restricted := auth.SmeAccess{Restricted: true, AllowedSmeIDs: map[uint]bool{1: true}}
	assert.True(t, restricted.Allows(1))
	assert.False(t, restricted.Allows(2))
	assert.False(t, auth.SmeAccess{Restricted: true}.Allows(1), "restricted user with no linked MSME")
}
