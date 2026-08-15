package application

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"usermanagement/internal/domain"
	"usermanagement/internal/ports"
)

type UserService struct {
	repository ports.UserStore
	now        func() time.Time
}

func NewUserService(repository ports.UserStore) *UserService {
	return &UserService{repository: repository, now: time.Now}
}

func (s *UserService) Create(ctx context.Context, input domain.CreateUserInput) (domain.User, error) {
	name, email, role, err := validateCreate(input)
	if err != nil {
		return domain.User{}, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, fmt.Errorf("hash password: %w", err)
	}

	return s.repository.Create(ctx, domain.User{
		Name:         name,
		Email:        email,
		Role:         role,
		PasswordHash: string(hash),
		CreatedAt:    s.now().UTC(),
	})
}

func (s *UserService) Get(ctx context.Context, id string) (domain.User, error) {
	if err := validateID(id); err != nil {
		return domain.User{}, err
	}
	return s.repository.FindByID(ctx, id)
}

func (s *UserService) List(ctx context.Context) ([]domain.User, error) {
	return s.repository.List(ctx)
}

func (s *UserService) Update(ctx context.Context, id string, input domain.UpdateUserInput) (domain.User, error) {
	if err := validateID(id); err != nil {
		return domain.User{}, err
	}
	if input.Name == nil && input.Email == nil {
		return domain.User{}, validationError("at least one field is required")
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return domain.User{}, validationError("name is required")
		}
		input.Name = &name
	}
	if input.Email != nil {
		email, err := normalizeEmail(*input.Email)
		if err != nil {
			return domain.User{}, err
		}
		input.Email = &email
	}
	return s.repository.Update(ctx, id, input)
}

func (s *UserService) Delete(ctx context.Context, id string) error {
	if err := validateID(id); err != nil {
		return err
	}
	return s.repository.Delete(ctx, id)
}

func validateCreate(input domain.CreateUserInput) (string, string, domain.Role, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return "", "", "", validationError("name is required")
	}
	email, err := normalizeEmail(input.Email)
	if err != nil {
		return "", "", "", err
	}
	if len(input.Password) < 8 {
		return "", "", "", validationError("password must be at least 8 characters")
	}
	role := input.Role
	if role == "" {
		role = domain.RoleUser
	}
	if !role.Valid() {
		return "", "", "", validationError("role must be user or admin")
	}
	return name, email, role, nil
}

func normalizeEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return "", validationError("email is invalid")
	}
	return email, nil
}

func validateID(id string) error {
	if len(id) != 24 {
		return validationError("id is invalid")
	}
	if _, err := hex.DecodeString(id); err != nil {
		return validationError("id is invalid")
	}
	return nil
}

func validationError(message string) error {
	return fmt.Errorf("%w: %s", ErrValidation, message)
}

func IsValidationError(err error) bool { return errors.Is(err, ErrValidation) }
