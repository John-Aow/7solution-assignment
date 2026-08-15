package application

import (
	"context"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"usermanagement/internal/domain"
)

type adminBootstrapRepository struct {
	user        domain.User
	findErr     error
	created     domain.User
	updatedID   string
	updatedRole domain.Role
}

func (r *adminBootstrapRepository) Create(_ context.Context, user domain.User) (domain.User, error) {
	r.created = user
	return user, nil
}

func (r *adminBootstrapRepository) FindByEmail(context.Context, string) (domain.User, error) {
	if r.findErr != nil {
		return domain.User{}, r.findErr
	}
	return r.user, nil
}

func (r *adminBootstrapRepository) UpdateRole(_ context.Context, id string, role domain.Role) (domain.User, error) {
	r.updatedID = id
	r.updatedRole = role
	r.user.Role = role
	return r.user, nil
}

func TestEnsureDefaultAdminCreatesAdmin(t *testing.T) {
	repository := &adminBootstrapRepository{findErr: ErrNotFound}
	if err := EnsureDefaultAdmin(context.Background(), repository, "ADMIN@example.com", "admin12345"); err != nil {
		t.Fatalf("EnsureDefaultAdmin() error = %v", err)
	}
	if repository.created.Email != "admin@example.com" || repository.created.Role != domain.RoleAdmin || repository.created.Name != "Default Admin" {
		t.Fatalf("unexpected default admin: %#v", repository.created)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(repository.created.PasswordHash), []byte("admin12345")); err != nil {
		t.Fatalf("default admin password was not hashed correctly: %v", err)
	}
}

func TestEnsureDefaultAdminIsIdempotentAndPromotesExistingUser(t *testing.T) {
	existingAdmin := &adminBootstrapRepository{user: domain.User{ID: "admin-1", Role: domain.RoleAdmin}}
	if err := EnsureDefaultAdmin(context.Background(), existingAdmin, "admin@example.com", "admin12345"); err != nil {
		t.Fatalf("existing admin error = %v", err)
	}
	if existingAdmin.created.Email != "" || existingAdmin.updatedID != "" {
		t.Fatalf("existing admin should not be changed: %#v", existingAdmin)
	}

	existingUser := &adminBootstrapRepository{user: domain.User{ID: "user-1", Role: domain.RoleUser}}
	if err := EnsureDefaultAdmin(context.Background(), existingUser, "admin@example.com", "admin12345"); err != nil {
		t.Fatalf("promote existing user error = %v", err)
	}
	if existingUser.updatedID != "user-1" || existingUser.updatedRole != domain.RoleAdmin {
		t.Fatalf("existing user was not promoted: %#v", existingUser)
	}
}

func TestEnsureDefaultAdminRejectsInvalidInput(t *testing.T) {
	repository := &adminBootstrapRepository{findErr: ErrNotFound}
	for name, input := range map[string][2]string{
		"invalid email":  {"not-an-email", "admin12345"},
		"short password": {"admin@example.com", "short"},
	} {
		t.Run(name, func(t *testing.T) {
			err := EnsureDefaultAdmin(context.Background(), repository, input[0], input[1])
			if !IsValidationError(err) {
				t.Fatalf("EnsureDefaultAdmin(%q, %q) error = %v, want validation error", input[0], input[1], err)
			}
		})
	}
}
