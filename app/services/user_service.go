package services

import (
	"fmt"
	"regexp"

	"github.com/goravel/framework/facades"
	"smedi-sme-db/app/auth"
	"smedi-sme-db/app/contracts"
	"smedi-sme-db/app/models"
)

// UserService implements user-specific business logic using the builder pattern
type UserService struct {
	contracts.CrudServiceContract // Embedded - automatically exposes all methods!
}

// NewUserService creates a new user service using the builder pattern
func NewUserService() *UserService {
	// Create service instance first
	userService := &UserService{}

	// Build the service with all required configurations
	service := contracts.NewServiceBuilder[models.User]("users", "id").
		WithSearchFields("name", "email").                                                  // REQUIRED
		WithSortFields("id", "name", "email", "created_at", "updated_at").                  // REQUIRED
		WithFilterFields("email", "is_active", "role", "is_super_admin", "email_verified"). // REQUIRED
		WithValidationRules(map[string]interface{}{                                         // REQUIRED
			"name":     "required|string|max:255",
			"email":    "required|email|unique:users,email",
			"password": "required|string|min:8",
			"role_id":  "exists:roles,id",
		}).
		WithRelations("Roles", "Creator", "Updater"). // Optional
		WithDefaultSort("created_at", "DESC").        // Optional
		WithSoftDeletes().                            // Optional
		WithScopeFiltering("users", "id").            // Optional
		WithBeforeCreate(func(data map[string]interface{}) error {
			// Hash password if provided
			if password, exists := data["password"]; exists && password != "" {
				if passwordStr, ok := password.(string); ok {
					hashedPassword, err := facades.Hash().Make(passwordStr)
					if err != nil {
						return fmt.Errorf("failed to hash password: %v", err)
					}
					data["password"] = hashedPassword
				}
			}

			// Set default is_active status
			if _, exists := data["is_active"]; !exists {
				data["is_active"] = true
			}

			return nil
		}).
		WithBeforeUpdate(func(id uint, data map[string]interface{}) error {
			// Hash password if being updated
			if password, exists := data["password"]; exists && password != "" {
				if passwordStr, ok := password.(string); ok {
					hashedPassword, err := facades.Hash().Make(passwordStr)
					if err != nil {
						return fmt.Errorf("failed to hash password: %v", err)
					}
					data["password"] = hashedPassword
				}
			} else {
				// Remove password field if empty to avoid updating it
				delete(data, "password")
			}

			return nil
		}).
		Build() // Returns a fully configured CrudServiceContract

	userService.CrudServiceContract = service

	// Set the actual service reference for proper method resolution
	contracts.SetActualServiceHelper(service, userService, "UserService")

	return userService
}

// User-specific methods beyond basic CRUD

// GetByEmail retrieves a user by email
func (s *UserService) GetByEmail(email string) (*models.User, error) {
	var user models.User
	err := facades.Orm().Query().
		Model(&models.User{}).
		Where("email = ?", email).
		With("Role").
		With("CreatedBy").
		With("UpdatedBy").
		First(&user)

	if err != nil {
		return nil, err
	}

	return &user, nil
}

// GetActiveUsers retrieves all active users
func (s *UserService) GetActiveUsers(req contracts.ListRequest) (*contracts.PaginatedResult, error) {
	// Add is_active filter to the request
	if req.Filters == nil {
		req.Filters = make(map[string]interface{})
	}
	req.Filters["is_active"] = true

	return s.GetList(req)
}

// DeactivateUser deactivates a user account
func (s *UserService) DeactivateUser(id uint) error {
	updateData := map[string]interface{}{
		"is_active": false,
	}

	_, err := s.Update(id, updateData)
	return err
}

// ActivateUser activates a user account
func (s *UserService) ActivateUser(id uint) error {
	updateData := map[string]interface{}{
		"is_active": true,
	}

	_, err := s.Update(id, updateData)
	return err
}

// AssignRole assigns a role to a user
func (s *UserService) AssignRole(userID uint, roleID uint) error {
	// Get the permission service to handle role assignment
	permService := auth.GetPermissionService()

	// Get user
	userInterface, err := s.CrudServiceContract.GetByID(userID)
	if err != nil {
		facades.Log().Error("AssignRole: user not found", map[string]interface{}{
			"user_id": userID,
			"error":   err.Error(),
		})
		return fmt.Errorf("user not found: %v", err)
	}

	user, ok := userInterface.(*models.User)
	if !ok {
		facades.Log().Error("AssignRole: invalid user type", map[string]interface{}{
			"user_id": userID,
			"type":    fmt.Sprintf("%T", userInterface),
		})
		return fmt.Errorf("invalid user type")
	}

	// Get the role by ID to get its slug
	var role models.Role
	err = facades.Orm().Query().Where("id = ?", roleID).First(&role)
	if err != nil {
		facades.Log().Error("AssignRole: failed to find role", map[string]interface{}{
			"role_id": roleID,
			"error":   err.Error(),
		})
		return fmt.Errorf("failed to find role: %v", err)
	}

	err = permService.AssignRole(user, role.Slug, nil)
	if err != nil {
		facades.Log().Error("AssignRole: permService.AssignRole failed", map[string]interface{}{
			"user_id":   userID,
			"role_id":   roleID,
			"role_slug": role.Slug,
			"error":     err.Error(),
		})
		return fmt.Errorf("failed to assign role: %v", err)
	}

	return nil
}

// GetAllRoles retrieves all available roles for the role pickers and filters on the users page.
// Permissions are deliberately not preloaded: the page only needs each role's id, name and slug.
func (s *UserService) GetAllRoles() ([]models.Role, error) {
	facades.Log().Info("GetAllRoles called")

	var roles []models.Role
	err := facades.Orm().Query().
		Model(&models.Role{}).
		Order("level DESC").
		Find(&roles)

	if err != nil {
		facades.Log().Error("GetAllRoles failed", map[string]interface{}{
			"error": err.Error(),
		})
		return nil, err
	}

	facades.Log().Info("GetAllRoles success", map[string]interface{}{
		"count": len(roles),
	})

	return roles, nil
}

// GetUserWithPermissions retrieves a user with their permissions loaded
func (s *UserService) GetUserWithPermissions(id uint) (*models.User, error) {
	var user models.User
	err := facades.Orm().Query().
		Model(&models.User{}).
		Where("id = ?", id).
		With("Role.Permissions").
		First(&user)

	if err != nil {
		return nil, err
	}

	return &user, nil
}

// UpdatePassword updates a user's password
func (s *UserService) UpdatePassword(userID uint, newPassword string) error {
	hashedPassword, err := facades.Hash().Make(newPassword)
	if err != nil {
		return fmt.Errorf("failed to hash password: %v", err)
	}

	updateData := map[string]interface{}{
		"password": hashedPassword,
	}

	_, err = s.Update(userID, updateData)
	return err
}

// GenerateAndSetPassword generates a new cryptographically random password for the
// user, persists its hash, and returns the plaintext password once so it can be
// shown to an admin (e.g. in a welcome email). The previous password is overwritten.
func (s *UserService) GenerateAndSetPassword(userID uint) (string, error) {
	newPassword := generateRandomPassword(12)
	if err := s.UpdatePassword(userID, newPassword); err != nil {
		return "", err
	}
	return newPassword, nil
}

// GetUserStatistics returns statistics about users
func (s *UserService) GetUserStatistics() (map[string]interface{}, error) {
	var stats struct {
		TotalUsers    int64
		ActiveUsers   int64
		InactiveUsers int64
		AdminUsers    int64
	}

	// Get total users
	stats.TotalUsers, _ = facades.Orm().Query().Model(&models.User{}).Count()

	// Get active users
	stats.ActiveUsers, _ = facades.Orm().Query().Model(&models.User{}).Where("is_active = ?", true).Count()

	// Get inactive users
	stats.InactiveUsers = stats.TotalUsers - stats.ActiveUsers

	// Get admin users (assuming there's an admin role)
	// Note: Count the super admins instead since user_roles doesn't have is_active field
	stats.AdminUsers, _ = facades.Orm().Query().
		Model(&models.User{}).
		Where("is_super_admin = ?", true).
		Count()

	return map[string]interface{}{
		"totalUsers":    stats.TotalUsers,
		"activeUsers":   stats.ActiveUsers,
		"inactiveUsers": stats.InactiveUsers,
		"superAdmins":   stats.AdminUsers, // Actually counting super admins
	}, nil
}

// GetColumnMapping returns the column mapping for UserService
func (s *UserService) GetColumnMapping() map[string]string {
	mapping := make(map[string]string)
	mapping["createdAt"] = "created_at"
	mapping["updatedAt"] = "updated_at"
	return mapping
}

// Create creates a new user with manual validation to work around Goravel's max/min bug
func (s *UserService) Create(data map[string]interface{}) (interface{}, error) {
	// Manual validation for string length (workaround for Goravel bug)
	if err := s.validateUserData(data, true); err != nil {
		return nil, err
	}

	// role_id is not a user column; it is handled here, per call. (It used to be passed
	// between before/after hooks through a variable shared by every request, so a failed
	// create could leave a role behind that was then applied to the next user saved.)
	roleID := takeRoleID(data)

	// Call the embedded service's Create method
	result, err := s.CrudServiceContract.Create(data)
	if err != nil || roleID == nil {
		return result, err
	}

	user := asUser(result)
	if user == nil {
		return result, nil
	}
	if err := s.AssignRole(user.ID, *roleID); err != nil {
		facades.Log().Error("Failed to assign role to new user", map[string]interface{}{
			"user_id": user.ID,
			"role_id": *roleID,
			"error":   err.Error(),
		})
	}

	// Reload so the response includes the assigned role
	if refreshed, getErr := s.CrudServiceContract.GetByID(user.ID); getErr == nil {
		return refreshed, nil
	}
	return result, nil
}

// Update updates a user with manual validation to work around Goravel's max/min bug
func (s *UserService) Update(id uint, data map[string]interface{}) (interface{}, error) {
	// Manual validation for string length (workaround for Goravel bug)
	if err := s.validateUserData(data, false); err != nil {
		return nil, err
	}

	// role_id is handled per call (see Create).
	roleID := takeRoleID(data)

	// Call the embedded service's Update method
	result, err := s.CrudServiceContract.Update(id, data)
	if err != nil || roleID == nil {
		return result, err
	}

	// Replace the user's roles with the requested one
	user := &models.User{}
	user.ID = id
	if err := facades.Orm().Query().Model(user).Association("Roles").Clear(); err != nil {
		facades.Log().Error("Failed to clear existing roles", map[string]interface{}{
			"user_id": id,
			"error":   err.Error(),
		})
	}
	if err := s.AssignRole(id, *roleID); err != nil {
		facades.Log().Error("Failed to update user role", map[string]interface{}{
			"user_id": id,
			"role_id": *roleID,
			"error":   err.Error(),
		})
	}

	// Reload so the response reflects the new role
	if refreshed, getErr := s.CrudServiceContract.GetByID(id); getErr == nil {
		return refreshed, nil
	}
	return result, nil
}

// takeRoleID removes role_id from data and returns it, if present and numeric.
func takeRoleID(data map[string]interface{}) *uint {
	raw, exists := data["role_id"]
	if !exists {
		return nil
	}
	delete(data, "role_id")
	var roleID uint
	switch v := raw.(type) {
	case float64:
		if v <= 0 {
			return nil
		}
		roleID = uint(v)
	case int:
		if v <= 0 {
			return nil
		}
		roleID = uint(v)
	case uint:
		roleID = v
	default:
		return nil
	}
	return &roleID
}

// asUser extracts the user from a CRUD service result.
func asUser(result interface{}) *models.User {
	switch u := result.(type) {
	case *models.User:
		return u
	case models.User:
		return &u
	}
	return nil
}

// GetFilterDefinitions returns filter definitions for the users resource
func (s *UserService) GetFilterDefinitions() []contracts.FilterDefinition {
	return []contracts.FilterDefinition{
		// Name filter - uses all string operators automatically
		contracts.NewFilterDefinition(
			"name",
			"Name",
			contracts.FilterTypeString,
			nil, // Will use GetOperatorsForType(FilterTypeString)
		),
		// Email filter - uses all string operators automatically
		contracts.NewFilterDefinition(
			"email",
			"Email",
			contracts.FilterTypeString,
			nil, // Will use GetOperatorsForType(FilterTypeString)
		),
		// Status filter - uses all enum operators automatically
		contracts.NewFilterDefinition(
			"status",
			"Status",
			contracts.FilterTypeEnum,
			&[]string{
				"ACTIVE",
				"INACTIVE",
				"PENDING",
			},
		),
		// Created date filter - uses all datetime operators automatically
		contracts.NewFilterDefinition(
			"created_at",
			"Created Date",
			contracts.FilterTypeDateTime,
			nil, // Will use GetOperatorsForType(FilterTypeDateTime)
		),
	}
}

// validateUserData manually validates user data to work around Goravel's max/min validation bug
func (s *UserService) validateUserData(data map[string]interface{}, isCreate bool) error {
	// Validate name
	if name, exists := data["name"]; exists {
		nameStr, ok := name.(string)
		if !ok {
			return fmt.Errorf("name must be a string")
		}
		if isCreate && nameStr == "" {
			return fmt.Errorf("name is required")
		}
		if len(nameStr) < 2 {
			return fmt.Errorf("name min length is 2 characters")
		}
		if len(nameStr) > 255 {
			return fmt.Errorf("name max length is 255 characters")
		}
	} else if isCreate {
		return fmt.Errorf("name is required")
	}

	// Validate email
	if email, exists := data["email"]; exists {
		emailStr, ok := email.(string)
		if !ok {
			return fmt.Errorf("email must be a string")
		}
		if isCreate && emailStr == "" {
			return fmt.Errorf("email is required")
		}
		if emailStr != "" {
			// Basic email validation
			emailRegex := regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
			if !emailRegex.MatchString(emailStr) {
				return fmt.Errorf("email format is invalid")
			}
			// Check for duplicate email on create
			if isCreate {
				var existingUser models.User
				err := facades.Orm().Query().Where("email = ?", emailStr).First(&existingUser)
				if err == nil && existingUser.ID > 0 {
					return fmt.Errorf("email already exists")
				}
			}
		}
		if len(emailStr) > 255 {
			return fmt.Errorf("email max length is 255 characters")
		}
	} else if isCreate {
		return fmt.Errorf("email is required")
	}

	// Validate password
	if password, exists := data["password"]; exists {
		passwordStr, ok := password.(string)
		if !ok {
			return fmt.Errorf("password must be a string")
		}
		if isCreate && passwordStr == "" {
			return fmt.Errorf("password is required")
		}
		if passwordStr != "" && len(passwordStr) < 8 {
			return fmt.Errorf("password min length is 8 characters")
		}
	} else if isCreate {
		return fmt.Errorf("password is required")
	}

	return nil
}
