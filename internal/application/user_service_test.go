package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"usermanagement/internal/domain"
)

type fakeUserRepository struct {
	created   domain.User
	createErr error
	byID      domain.User
	getErr    error
	byEmail   domain.User
	findErr   error
	users     []domain.User
	listErr   error
	updated   domain.User
	updateErr error
	deleteErr error
	deletedID string
}

func (f *fakeUserRepository) Create(_ context.Context, user domain.User) (domain.User, error) {
	if f.createErr != nil {
		return domain.User{}, f.createErr
	}
	user.ID = "user-1"
	f.created = user
	return user, nil
}
func (f *fakeUserRepository) FindByID(context.Context, string) (domain.User, error) {
	if f.getErr != nil {
		return domain.User{}, f.getErr
	}
	return f.byID, nil
}
func (f *fakeUserRepository) FindByEmail(context.Context, string) (domain.User, error) {
	if f.findErr != nil {
		return domain.User{}, f.findErr
	}
	return f.byEmail, nil
}
func (f *fakeUserRepository) List(context.Context) ([]domain.User, error) {
	return f.users, f.listErr
}
func (f *fakeUserRepository) Update(context.Context, string, domain.UpdateUserInput) (domain.User, error) {
	return f.updated, f.updateErr
}
func (f *fakeUserRepository) Delete(_ context.Context, id string) error {
	f.deletedID = id
	return f.deleteErr
}

func TestUserServiceCreateHashesPassword(t *testing.T) {
	repo := &fakeUserRepository{}
	service := NewUserService(repo)
	service.now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	user, err := service.Create(context.Background(), domain.CreateUserInput{Name: " Alice ", Email: "ALICE@example.com", Password: "password123"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if user.Email != "alice@example.com" || user.Name != "Alice" {
		t.Fatalf("unexpected normalized user: %#v", user)
	}
	if user.Role != domain.RoleUser {
		t.Fatalf("default role = %q, want %q", user.Role, domain.RoleUser)
	}
	if repo.created.PasswordHash == "password123" {
		t.Fatal("password was not hashed")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(repo.created.PasswordHash), []byte("password123")); err != nil {
		t.Fatalf("password hash mismatch: %v", err)
	}
}

func TestUserServiceAcceptsAdminRole(t *testing.T) {
	repo := &fakeUserRepository{}
	service := NewUserService(repo)
	user, err := service.Create(context.Background(), domain.CreateUserInput{
		Name: "Admin", Email: "admin@example.com", Password: "password123", Role: domain.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if user.Role != domain.RoleAdmin || repo.created.Role != domain.RoleAdmin {
		t.Fatalf("admin role was not persisted: user=%q created=%q", user.Role, repo.created.Role)
	}
}

func TestUserServiceCreateRejectsInvalidInput(t *testing.T) {
	service := NewUserService(&fakeUserRepository{})
	_, err := service.Create(context.Background(), domain.CreateUserInput{Name: "", Email: "not-an-email", Password: "short"})
	if !IsValidationError(err) {
		t.Fatalf("expected validation error, got %v", err)
	}
}

func TestUserServiceCRUDAndRepositoryErrors(t *testing.T) {
	const id = "507f1f77bcf86cd799439011"
	repo := &fakeUserRepository{
		byID:    domain.User{ID: id, Name: "Alice"},
		users:   []domain.User{{ID: id, Name: "Alice"}},
		updated: domain.User{ID: id, Name: "Alice Smith"},
	}
	service := NewUserService(repo)

	if _, err := service.Get(context.Background(), id); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if users, err := service.List(context.Background()); err != nil || len(users) != 1 {
		t.Fatalf("List() = %#v, %v", users, err)
	}
	name := "Alice Smith"
	if _, err := service.Update(context.Background(), id, domain.UpdateUserInput{Name: &name}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if err := service.Delete(context.Background(), id); err != nil || repo.deletedID != id {
		t.Fatalf("Delete() error = %v, id = %q", err, repo.deletedID)
	}

	databaseError := errors.New("database unavailable")
	repo.listErr = databaseError
	if _, err := service.List(context.Background()); !errors.Is(err, databaseError) {
		t.Fatalf("List() error = %v, want database error", err)
	}
}

func TestUserServiceRejectsInvalidIDAndDuplicateEmail(t *testing.T) {
	service := NewUserService(&fakeUserRepository{createErr: ErrDuplicateEmail})
	if _, err := service.Get(context.Background(), "bad-id"); !IsValidationError(err) {
		t.Fatalf("Get() error = %v, want validation error", err)
	}
	_, err := service.Create(context.Background(), domain.CreateUserInput{Name: "Alice", Email: "alice@example.com", Password: "password123"})
	if !errors.Is(err, ErrDuplicateEmail) {
		t.Fatalf("Create() error = %v, want duplicate email", err)
	}
}

func TestUserServiceValidationAndRepositoryErrors(t *testing.T) {
	const id = "507f1f77bcf86cd799439011"
	if _, err := NewUserService(&fakeUserRepository{getErr: errors.New("get failed")}).Get(context.Background(), id); err == nil {
		t.Fatal("Get() should return repository error")
	}
	if _, err := NewUserService(&fakeUserRepository{createErr: errors.New("create failed")}).Create(context.Background(), domain.CreateUserInput{Name: "Alice", Email: "alice@example.com", Password: "password123"}); err == nil {
		t.Fatal("Create() should return repository error")
	}

	service := NewUserService(&fakeUserRepository{})
	if _, err := service.Update(context.Background(), id, domain.UpdateUserInput{}); !IsValidationError(err) {
		t.Fatalf("empty Update() error = %v", err)
	}
	empty := "  "
	if _, err := service.Update(context.Background(), id, domain.UpdateUserInput{Name: &empty}); !IsValidationError(err) {
		t.Fatalf("empty name Update() error = %v", err)
	}
	invalidEmail := "invalid"
	if _, err := service.Update(context.Background(), id, domain.UpdateUserInput{Email: &invalidEmail}); !IsValidationError(err) {
		t.Fatalf("invalid email Update() error = %v", err)
	}

	validName := "Alice Smith"
	updateErr := errors.New("update failed")
	if _, err := NewUserService(&fakeUserRepository{updateErr: updateErr}).Update(context.Background(), id, domain.UpdateUserInput{Name: &validName}); !errors.Is(err, updateErr) {
		t.Fatalf("Update() repository error = %v", err)
	}
	deleteErr := errors.New("delete failed")
	if err := NewUserService(&fakeUserRepository{deleteErr: deleteErr}).Delete(context.Background(), id); !errors.Is(err, deleteErr) {
		t.Fatalf("Delete() repository error = %v", err)
	}
}

func TestAuthServiceLogin(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repo := &fakeUserRepository{byEmail: domain.User{ID: "user-1", PasswordHash: string(hash)}}
	tokens := NewTokenService("access-secret", "refresh-secret", time.Hour, 7*24*time.Hour)
	auth := NewAuthService(repo, tokens)
	token, err := auth.Login(context.Background(), "alice@example.com", "password123")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if _, err := tokens.Validate(token); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	_, err = auth.Login(context.Background(), "alice@example.com", "wrong-password")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected invalid credentials, got %v", err)
	}
}

func TestAuthServiceRejectsInvalidLoginAndRefresh(t *testing.T) {
	tokens := NewTokenService("access-secret", "refresh-secret", time.Hour, 7*24*time.Hour)
	auth := NewAuthService(&fakeUserRepository{}, tokens)
	for _, input := range [][2]string{{"", "password123"}, {"alice@example.com", ""}} {
		if _, err := auth.LoginTokens(context.Background(), input[0], input[1]); !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("LoginTokens(%q, ...) error = %v", input[0], err)
		}
	}
	if _, err := auth.Refresh("not-a-refresh-token"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Refresh() error = %v", err)
	}
}

func TestTokenServiceRejectsWrongAlgorithmAndExpiredToken(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	service := NewTokenService("access-secret", "refresh-secret", time.Hour, 7*24*time.Hour)
	service.now = func() time.Time { return now }
	wrongAlgorithm, err := jwt.NewWithClaims(jwt.SigningMethodHS384, jwt.RegisteredClaims{Subject: "user-1", ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))}).SignedString([]byte("access-secret"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Validate(wrongAlgorithm); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong algorithm error = %v", err)
	}
	expired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "user-1", ExpiresAt: jwt.NewNumericDate(now.Add(-time.Hour))}).SignedString([]byte("access-secret"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Validate(expired); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expired token error = %v", err)
	}
}

func TestTokenServiceCreatesExpiringAccessAndRefreshTokens(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	service := NewTokenService("access-secret", "refresh-secret", time.Hour, 24*time.Hour)
	service.now = func() time.Time { return now }

	pair, err := service.CreatePair("user-1")
	if err != nil {
		t.Fatalf("CreatePair() error = %v", err)
	}
	if pair.AccessToken == "" || pair.RefreshToken == "" || pair.AccessToken == pair.RefreshToken {
		t.Fatalf("unexpected token pair: %#v", pair)
	}
	if _, err := service.Validate(pair.AccessToken); err != nil {
		t.Fatalf("access token validation error = %v", err)
	}
	if _, err := service.ValidateRefresh(pair.RefreshToken); err != nil {
		t.Fatalf("refresh token validation error = %v", err)
	}
	if _, err := service.Validate(pair.RefreshToken); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("refresh token accepted as access token: %v", err)
	}

	service.now = func() time.Time { return now.Add(2 * time.Hour) }
	if _, err := service.Validate(pair.AccessToken); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expired access token error = %v", err)
	}
	if _, err := service.ValidateRefresh(pair.RefreshToken); err != nil {
		t.Fatalf("unexpired refresh token validation error = %v", err)
	}

	service.now = func() time.Time { return now.Add(25 * time.Hour) }
	if _, err := service.ValidateRefresh(pair.RefreshToken); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expired refresh token error = %v", err)
	}
}

func TestTokenServiceIncludesRoleInPrincipal(t *testing.T) {
	service := NewTokenService("access-secret", "refresh-secret", time.Hour, 24*time.Hour)
	pair, err := service.CreatePairForRole("admin-1", domain.RoleAdmin)
	if err != nil {
		t.Fatalf("CreatePairForRole() error = %v", err)
	}
	principal, err := service.ValidatePrincipal(pair.AccessToken)
	if err != nil {
		t.Fatalf("ValidatePrincipal() error = %v", err)
	}
	if principal.Subject != "admin-1" || principal.Role != domain.RoleAdmin {
		t.Fatalf("unexpected principal: %#v", principal)
	}
}

func TestTokenServiceUsesSeparateSigningSecrets(t *testing.T) {
	service := NewTokenService("access-secret", "refresh-secret", time.Hour, 24*time.Hour)
	pair, err := service.CreatePair("user-1")
	if err != nil {
		t.Fatalf("CreatePair() error = %v", err)
	}

	wrongAccessSecret := NewTokenService("wrong-access", "refresh-secret", time.Hour, 24*time.Hour)
	if _, err := wrongAccessSecret.Validate(pair.AccessToken); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("access token accepted with wrong access secret: %v", err)
	}
	if _, err := wrongAccessSecret.ValidateRefresh(pair.RefreshToken); err != nil {
		t.Fatalf("refresh token rejected with correct refresh secret: %v", err)
	}

	wrongRefreshSecret := NewTokenService("access-secret", "wrong-refresh", time.Hour, 24*time.Hour)
	if _, err := wrongRefreshSecret.ValidateRefresh(pair.RefreshToken); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("refresh token accepted with wrong refresh secret: %v", err)
	}
}

func TestTokenServiceRejectsTokenWithoutExpiration(t *testing.T) {
	service := NewTokenService("access-secret", "refresh-secret", time.Hour, 7*24*time.Hour)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "user-1"}).SignedString([]byte("access-secret"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Validate(token); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("token without expiration error = %v", err)
	}
}
