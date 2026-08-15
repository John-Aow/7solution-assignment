package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"

	"usermanagement/internal/domain"
	"usermanagement/internal/ports"
)

// EnsureDefaultAdmin creates the configured admin when it does not exist and
// promotes an existing account with the same email. It is safe to call on each
// application startup.
func EnsureDefaultAdmin(ctx context.Context, repository ports.AdminBootstrapStore, email, password string) error {
	email, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	if len(password) < 8 {
		return validationError("default admin password must be at least 8 characters")
	}

	user, err := repository.FindByEmail(ctx, email)
	switch {
	case err == nil:
		if user.Role == domain.RoleAdmin {
			return nil
		}
		_, err := repository.UpdateRole(ctx, user.ID, domain.RoleAdmin)
		if err != nil {
			return fmt.Errorf("promote default admin: %w", err)
		}
		return nil
	case !errors.Is(err, ErrNotFound):
		return fmt.Errorf("find default admin: %w", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash default admin password: %w", err)
	}
	_, err = repository.Create(ctx, domain.User{
		Name:         "Default Admin",
		Email:        email,
		Role:         domain.RoleAdmin,
		PasswordHash: string(hash),
		CreatedAt:    time.Now().UTC(),
	})
	if err != nil {
		return fmt.Errorf("create default admin: %w", err)
	}
	return nil
}
