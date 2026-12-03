package sme

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"smedi-sme-db/app/models"
	"smedi-sme-db/tests"
	"smedi-sme-db/tests/helpers"
)

// SmeTenancyTestSuite verifies that MSME portal users (sme-user role only) are confined to
// their own MSME, even though the sme-user role is granted unscoped MSME permissions.
type SmeTenancyTestSuite struct {
	suite.Suite
	tests.TestCase

	server     *httptest.Server
	client     *http.Client
	authCookie *http.Cookie

	ownSmeID   uint
	otherSmeID uint
}

const (
	tenancyUserEmail  = "tenancy-owner@example.com"
	tenancyOtherEmail = "tenancy-victim@example.com"
)

func TestSmeTenancyTestSuite(t *testing.T) {
	suite.Run(t, &SmeTenancyTestSuite{})
}

func (s *SmeTenancyTestSuite) SetupSuite() {
	s.server = httptest.NewServer(facades.Route())
	jar, _ := cookiejar.New(nil)
	s.client = &http.Client{
		Jar:     jar,
		Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func (s *SmeTenancyTestSuite) TearDownSuite() {
	if s.server != nil {
		s.server.Close()
	}
}

func (s *SmeTenancyTestSuite) cleanup() {
	q := facades.Orm().Query()
	q.Exec("DELETE FROM primary_business_owner")
	q.Exec("DELETE FROM additional_business_members")
	q.Exec("DELETE FROM business_formalisation")
	q.Exec("DELETE FROM business_employee_summary")
	q.Exec("DELETE FROM smes")
	q.Exec("DELETE FROM user_roles WHERE user_id IN (SELECT id FROM users WHERE email = ?)", tenancyUserEmail)
	q.Exec("DELETE FROM users WHERE email = ?", tenancyUserEmail)
	q.Exec("DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE slug = 'sme-user')")
	q.Exec("DELETE FROM roles WHERE slug = 'sme-user'")
	q.Exec("DELETE FROM permissions WHERE slug LIKE 'tenancy_%' OR slug LIKE 'smes_%' OR slug LIKE 'primary_business_owners_%' OR slug LIKE 'additional_business_members_%'")
}

func (s *SmeTenancyTestSuite) SetupTest() {
	s.cleanup()
	s.RefreshDatabase()

	// sme-user role with unscoped (by_all) grants, exactly like the RBAC seeder.
	role := &models.Role{Name: "MSME User", Slug: "sme-user", Level: 60, IsActive: true}
	s.Require().Nil(facades.Orm().Query().Create(role))
	for _, resource := range []string{"smes", "primary_business_owners", "additional_business_members"} {
		for _, action := range []string{"read", "update", "create", "delete"} {
			slug := fmt.Sprintf("%s_%s", resource, action)
			perm := &models.Permission{Name: slug, Slug: slug, Scope: "by_all"}
			s.Require().Nil(facades.Orm().Query().Create(perm))
			s.Require().Nil(helpers.AssignPermissionToRole(role, perm, "by_all"))
		}
	}

	_, err := helpers.SetupJWTUser(tenancyUserEmail, "password", role)
	s.Require().Nil(err)

	s.ownSmeID = s.insertSme("Own Business", tenancyUserEmail)
	s.otherSmeID = s.insertSme("Victim Business", tenancyOtherEmail)

	s.authCookie = s.login(tenancyUserEmail, "password")
	s.Require().NotNil(s.authCookie)
}

func (s *SmeTenancyTestSuite) TearDownTest() {
	s.cleanup()
}

func (s *SmeTenancyTestSuite) insertSme(name, ownerEmail string) uint {
	var row struct {
		ID uint `gorm:"column:id"`
	}
	err := facades.Orm().Query().Raw(
		`INSERT INTO smes (usme_number, name, business_category, sector, contact_phone, contact_email, is_active, created_at, updated_at)
		 VALUES (?, ?, 'retail', 'commerce', '0991234567', ?, true, NOW(), NOW()) RETURNING id`,
		"USME-"+name, name, ownerEmail,
	).Scan(&row)
	s.Require().Nil(err)
	s.Require().NotZero(row.ID)

	_, err = facades.Orm().Query().Exec(
		`INSERT INTO primary_business_owner (first_name, last_name, nationality, national_id_number, date_of_birth, gender,
		  education_level, malawian_status, phone_number, email, sme_id, created_at, updated_at)
		 VALUES ('Test', 'Owner', 'Malawian', 'ID123', '1990-01-01', 'MALE', 'tertiary', 'citizen', '0991234567', ?, ?, NOW(), NOW())`,
		ownerEmail, row.ID,
	)
	s.Require().Nil(err)
	return row.ID
}

func (s *SmeTenancyTestSuite) login(email, password string) *http.Cookie {
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	resp, err := s.client.Post(s.server.URL+"/api/auth/login", "application/json", bytes.NewBuffer(body))
	s.Require().Nil(err)
	defer resp.Body.Close()
	for _, c := range resp.Cookies() {
		if c.Name == "token" {
			return c
		}
	}
	return nil
}

func (s *SmeTenancyTestSuite) request(method, path string, body interface{}) (int, map[string]interface{}) {
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	req, _ := http.NewRequest(method, s.server.URL+path, bytes.NewBuffer(payload))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(s.authCookie)
	resp, err := s.client.Do(req)
	s.Require().Nil(err)
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var result map[string]interface{}
	_ = json.Unmarshal(raw, &result)
	return resp.StatusCode, result
}

func (s *SmeTenancyTestSuite) TestCanReadOwnSmeSubResources() {
	status, _ := s.request("GET", fmt.Sprintf("/api/smes/%d/primary_business_owner", s.ownSmeID), nil)
	s.Equal(http.StatusOK, status)

	status, _ = s.request("GET", fmt.Sprintf("/api/smes/%d", s.ownSmeID), nil)
	s.Equal(http.StatusOK, status)
}

func (s *SmeTenancyTestSuite) TestCannotReadOtherSme() {
	status, _ := s.request("GET", fmt.Sprintf("/api/smes/%d/primary_business_owner", s.otherSmeID), nil)
	s.Equal(http.StatusForbidden, status)

	status, _ = s.request("GET", fmt.Sprintf("/api/smes/%d", s.otherSmeID), nil)
	s.Equal(http.StatusForbidden, status)
}

func (s *SmeTenancyTestSuite) TestCannotListOrBulkUpdateSmes() {
	status, _ := s.request("GET", "/api/smes", nil)
	s.Equal(http.StatusForbidden, status)

	status, _ = s.request("POST", "/api/smes/bulk-deactivate", map[string]interface{}{"ids": []uint{s.otherSmeID}})
	s.Equal(http.StatusForbidden, status)

	var active bool
	s.Nil(facades.Orm().Query().Table("smes").Where("id = ?", s.otherSmeID).Pluck("is_active", &active))
	s.True(active)
}

func (s *SmeTenancyTestSuite) TestCannotUpdateOtherSme() {
	status, _ := s.request("PUT", fmt.Sprintf("/api/smes/%d", s.otherSmeID), map[string]interface{}{"name": "Hijacked"})
	s.Equal(http.StatusForbidden, status)

	var name string
	s.Nil(facades.Orm().Query().Table("smes").Where("id = ?", s.otherSmeID).Pluck("name", &name))
	s.Equal("Victim Business", name)
}

func (s *SmeTenancyTestSuite) memberPayload(smeID uint) map[string]interface{} {
	return map[string]interface{}{
		"sme_id":       smeID,
		"first_name":   "New",
		"last_name":    "Member",
		"gender":       "FEMALE",
		"nationality":  "Malawian",
		"phone_number": "0991112222",
		"email":        "new-member@example.com",
	}
}

func (s *SmeTenancyTestSuite) TestCanAddMemberToOwnSme() {
	status, body := s.request("POST", "/api/additional_business_members", s.memberPayload(s.ownSmeID))
	s.Equal(http.StatusCreated, status, "%v", body)
}

func (s *SmeTenancyTestSuite) TestCannotAddMemberToOtherSme() {
	status, _ := s.request("POST", "/api/additional_business_members", s.memberPayload(s.otherSmeID))
	s.NotEqual(http.StatusCreated, status)

	var count int64
	count, err := facades.Orm().Query().Table("additional_business_members").Where("sme_id = ?", s.otherSmeID).Count()
	s.Nil(err)
	s.Zero(count)
}

func (s *SmeTenancyTestSuite) TestMySmeOwnerUpdateIgnoresSmeIDAndEmail() {
	status, _ := s.request("PUT", "/api/my-sme/primary-owner", map[string]interface{}{
		"sme_id":       s.otherSmeID,
		"email":        tenancyOtherEmail,
		"phone_number": "0888000000",
	})
	s.Equal(http.StatusOK, status)

	var owner struct {
		SmeID       uint   `gorm:"column:sme_id"`
		Email       string `gorm:"column:email"`
		PhoneNumber string `gorm:"column:phone_number"`
	}
	s.Nil(facades.Orm().Query().Raw(
		"SELECT sme_id, email, phone_number FROM primary_business_owner WHERE email = ? AND sme_id = ?",
		tenancyUserEmail, s.ownSmeID,
	).Scan(&owner))
	s.Equal(s.ownSmeID, owner.SmeID)
	s.Equal(tenancyUserEmail, owner.Email)
	s.Equal("0888000000", owner.PhoneNumber)
}

func (s *SmeTenancyTestSuite) TestMySmeUpdateIgnoresAdminFields() {
	status, _ := s.request("PUT", "/api/my-sme", map[string]interface{}{
		"is_active":      false,
		"classification": "Medium",
		"usme_number":    "HIJACK",
		"website":        "https://example.com",
	})
	s.Equal(http.StatusOK, status)

	var sme struct {
		IsActive       bool   `gorm:"column:is_active"`
		Classification string `gorm:"column:classification"`
		UsmeNumber     string `gorm:"column:usme_number"`
	}
	s.Nil(facades.Orm().Query().Raw(
		"SELECT is_active, classification, usme_number FROM smes WHERE id = ?", s.ownSmeID,
	).Scan(&sme))
	s.True(sme.IsActive)
	s.NotEqual("Medium", sme.Classification)
	s.Equal("USME-Own Business", sme.UsmeNumber)
}

func (s *SmeTenancyTestSuite) directorySearch(withAuth bool) []interface{} {
	req, _ := http.NewRequest("GET", s.server.URL+"/api/directory/search?search=Business", nil)
	if withAuth {
		req.AddCookie(s.authCookie)
	}
	resp, err := s.client.Do(req)
	s.Require().Nil(err)
	defer resp.Body.Close()
	s.Require().Equal(http.StatusOK, resp.StatusCode)
	raw, _ := io.ReadAll(resp.Body)
	var result map[string]interface{}
	s.Require().Nil(json.Unmarshal(raw, &result))
	smes, _ := result["smes"].([]interface{})
	s.Require().NotEmpty(smes)
	return smes
}

func (s *SmeTenancyTestSuite) TestDirectoryHidesContactsFromAnonymousViewers() {
	for _, item := range s.directorySearch(false) {
		sme := item.(map[string]interface{})
		s.Empty(sme["contact_phone"])
		s.Empty(sme["contact_email"])
	}
}

func (s *SmeTenancyTestSuite) TestDirectoryShowsContactsToQualifiedViewers() {
	// Below the threshold: still hidden.
	_, err := facades.Orm().Query().Exec(
		"INSERT INTO business_formalisation (sme_id, formalisation_score, created_at, updated_at) VALUES (?, 10, NOW(), NOW())",
		s.ownSmeID,
	)
	s.Require().Nil(err)
	for _, item := range s.directorySearch(true) {
		s.Empty(item.(map[string]interface{})["contact_email"])
	}

	// Linked MSME (via primary owner email) meets the threshold: visible.
	_, err = facades.Orm().Query().Exec("UPDATE business_formalisation SET formalisation_score = 90 WHERE sme_id = ?", s.ownSmeID)
	s.Require().Nil(err)
	for _, item := range s.directorySearch(true) {
		s.NotEmpty(item.(map[string]interface{})["contact_email"])
	}
}

func (s *SmeTenancyTestSuite) TestLoginDoesNotExposeTokenToJavaScript() {
	body, _ := json.Marshal(map[string]string{"email": tenancyUserEmail, "password": "password"})
	resp, err := s.client.Post(s.server.URL+"/api/auth/login", "application/json", bytes.NewBuffer(body))
	s.Require().Nil(err)
	defer resp.Body.Close()

	var tokenCookie *http.Cookie
	for _, c := range resp.Cookies() {
		s.NotEqual("sse_token", c.Name, "JWT must not be set in a JS-readable cookie")
		if c.Name == "token" {
			tokenCookie = c
		}
	}
	s.Require().NotNil(tokenCookie)
	s.True(tokenCookie.HttpOnly)
	s.Equal(http.SameSiteLaxMode, tokenCookie.SameSite)
}

func (s *SmeTenancyTestSuite) TestQueryStringTokenIsRejected() {
	// Fresh client with no cookie jar, so only the query string could authenticate.
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// Auth failures redirect to /una rather than returning 401.
	resp, err := client.Get(s.server.URL + "/api/auth/me?token=" + s.authCookie.Value)
	s.Require().Nil(err)
	resp.Body.Close()
	s.Equal(http.StatusFound, resp.StatusCode)

	req, _ := http.NewRequest("GET", s.server.URL+"/api/auth/me", nil)
	req.AddCookie(s.authCookie)
	resp, err = client.Do(req)
	s.Require().Nil(err)
	resp.Body.Close()
	s.Equal(http.StatusOK, resp.StatusCode)
}

func (s *SmeTenancyTestSuite) TestStaffPagesRedirectPortalUsers() {
	for _, path := range []string{"/admin/smes", "/admin/applications", "/dashboard"} {
		req, _ := http.NewRequest("GET", s.server.URL+path, nil)
		req.AddCookie(s.authCookie)
		resp, err := s.client.Do(req)
		s.Require().Nil(err)
		resp.Body.Close()
		s.Equal(http.StatusFound, resp.StatusCode, path)
		s.Equal("/portal", resp.Header.Get("Location"), path)
	}

	// Inertia navigations get a 409 + X-Inertia-Location instead of a plain redirect.
	req, _ := http.NewRequest("GET", s.server.URL+"/admin/smes", nil)
	req.Header.Set("X-Inertia", "true")
	req.AddCookie(s.authCookie)
	resp, err := s.client.Do(req)
	s.Require().Nil(err)
	resp.Body.Close()
	s.Equal(http.StatusConflict, resp.StatusCode)
	s.Equal("/portal", resp.Header.Get("X-Inertia-Location"))
}

func (s *SmeTenancyTestSuite) TestAmendmentsOnlyForOwnSme() {
	defer facades.Orm().Query().Exec("DELETE FROM applications")

	status, _ := s.request("POST", "/api/applications/amendment", map[string]interface{}{
		"sme_id":        s.otherSmeID,
		"change_reason": "hijack",
	})
	s.Equal(http.StatusForbidden, status)

	status, _ = s.request("GET", fmt.Sprintf("/api/applications/amendment/pending/%d", s.otherSmeID), nil)
	s.Equal(http.StatusForbidden, status)

	count, err := facades.Orm().Query().Table("applications").Where("sme_id = ?", s.otherSmeID).Count()
	s.Nil(err)
	s.Zero(count)

	status, body := s.request("POST", "/api/applications/amendment", map[string]interface{}{
		"sme_id":        s.ownSmeID,
		"change_reason": "update details",
	})
	s.Equal(http.StatusCreated, status, "%v", body)
}

func (s *SmeTenancyTestSuite) TestRoleManagerCannotGrantPermissions() {
	const email = "role-manager@example.com"
	q := facades.Orm().Query()
	defer func() {
		q.Exec("DELETE FROM user_roles WHERE user_id IN (SELECT id FROM users WHERE email = ?)", email)
		q.Exec("DELETE FROM users WHERE email = ?", email)
		q.Exec("DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE slug = 'role-manager')")
		q.Exec("DELETE FROM roles WHERE slug = 'role-manager'")
		q.Exec("DELETE FROM permissions WHERE slug = 'roles_update'")
	}()

	role := &models.Role{Name: "Role Manager", Slug: "role-manager", Level: 80, IsActive: true}
	s.Require().Nil(q.Create(role))
	perm := &models.Permission{Name: "roles_update", Slug: "roles_update", Scope: "by_all"}
	s.Require().Nil(q.Create(perm))
	s.Require().Nil(helpers.AssignPermissionToRole(role, perm, "by_all"))
	_, err := helpers.SetupJWTUser(email, "password", role)
	s.Require().Nil(err)

	cookie := s.login(email, "password")
	s.Require().NotNil(cookie)

	payload, _ := json.Marshal(map[string]interface{}{"role_id": role.ID, "service": "smes", "action": "delete"})
	req, _ := http.NewRequest("POST", s.server.URL+"/api/permissions/assign", bytes.NewBuffer(payload))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	resp, err := s.client.Do(req)
	s.Require().Nil(err)
	resp.Body.Close()
	s.Equal(http.StatusForbidden, resp.StatusCode)

	count, err := q.Table("role_permissions").Where("role_id = ?", role.ID).Count()
	s.Nil(err)
	s.Equal(int64(1), count, "only the original roles_update grant")
}

func (s *SmeTenancyTestSuite) insertNotice(published bool, minScore int, openOffsetDays, closeOffsetDays int) uint {
	var row struct {
		ID uint `gorm:"column:id"`
	}
	err := facades.Orm().Query().Raw(
		`INSERT INTO procurement_notices (procured_by, procurement_type, market_approach, invitation, ref_no,
		  open_date, close_date, partners, qualifying_districts, is_published, organization, classification,
		  interested_smes, details, application_details, minimum_qualifying_score, created_at, updated_at)
		 VALUES ('Gov', 'Goods', 'National', 'open', 'REF-1', CURRENT_DATE + ?::int, CURRENT_DATE + ?::int,
		  '[]', '[]', ?, 'Ministry', '[]', '[]', 'details', 'apply', ?, NOW(), NOW()) RETURNING id`,
		openOffsetDays, closeOffsetDays, published, minScore,
	).Scan(&row)
	s.Require().Nil(err)
	return row.ID
}

func (s *SmeTenancyTestSuite) interestedSmes(id uint) []string {
	var row struct {
		Raw string `gorm:"column:interested_smes"`
	}
	s.Require().Nil(facades.Orm().Query().Raw("SELECT interested_smes::text AS interested_smes FROM procurement_notices WHERE id = ?", id).Scan(&row))
	var values []string
	s.Require().Nil(json.Unmarshal([]byte(row.Raw), &values))
	return values
}

func (s *SmeTenancyTestSuite) TestShowAndWithdrawInterest() {
	defer facades.Orm().Query().Exec("DELETE FROM procurement_notices")
	id := s.insertNotice(true, 0, -1, 5)
	path := fmt.Sprintf("/api/portal/opportunities/%d/interest", id)

	status, body := s.request("POST", path, nil)
	s.Require().Equal(http.StatusOK, status, "%v", body)
	s.Equal(float64(1), body["interested_count"])

	// Idempotent
	status, body = s.request("POST", path, nil)
	s.Equal(http.StatusOK, status)
	s.Equal(float64(1), body["interested_count"])
	s.Equal([]string{"USME-Own Business"}, s.interestedSmes(id))

	status, body = s.request("DELETE", path, nil)
	s.Equal(http.StatusOK, status, "%v", body)
	s.Equal(float64(0), body["interested_count"])
	s.Empty(s.interestedSmes(id))
}

func (s *SmeTenancyTestSuite) TestShowInterestRequiresEligibility() {
	defer facades.Orm().Query().Exec("DELETE FROM procurement_notices")
	cases := map[string]uint{
		"unpublished":    s.insertNotice(false, 0, -1, 5),
		"score too low":  s.insertNotice(true, 50, -1, 5),
		"already closed": s.insertNotice(true, 0, -10, -1),
		"not yet opened": s.insertNotice(true, 0, 2, 5),
	}
	for name, id := range cases {
		status, _ := s.request("POST", fmt.Sprintf("/api/portal/opportunities/%d/interest", id), nil)
		s.Equal(http.StatusForbidden, status, name)
		s.Empty(s.interestedSmes(id), name)
	}
}

func (s *SmeTenancyTestSuite) TestAttendAndUnattendEvent() {
	defer facades.Orm().Query().Exec("DELETE FROM events")
	var row struct {
		ID uint `gorm:"column:id"`
	}
	s.Require().Nil(facades.Orm().Query().Raw(
		`INSERT INTO events (title, description, date, venue, partners, district, attending_smes, created_at, updated_at)
		 VALUES ('Expo', 'desc', CURRENT_DATE + 3, 'Hall', '[]', 'Blantyre', '[]', NOW(), NOW()) RETURNING id`,
	).Scan(&row))
	path := fmt.Sprintf("/api/portal/events/%d/attend", row.ID)

	attending := func() []uint {
		var r struct {
			Raw string `gorm:"column:attending_smes"`
		}
		s.Require().Nil(facades.Orm().Query().Raw("SELECT attending_smes::text AS attending_smes FROM events WHERE id = ?", row.ID).Scan(&r))
		var ids []uint
		s.Require().Nil(json.Unmarshal([]byte(r.Raw), &ids))
		return ids
	}

	status, body := s.request("POST", path, nil)
	s.Require().Equal(http.StatusOK, status, "%v", body)
	status, _ = s.request("POST", path, nil)
	s.Equal(http.StatusOK, status)
	s.Equal([]uint{s.ownSmeID}, attending())

	status, body = s.request("DELETE", path, nil)
	s.Equal(http.StatusOK, status, "%v", body)
	s.Empty(attending())
}
