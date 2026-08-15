package httpadapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"usermanagement/internal/application"
	"usermanagement/internal/domain"
)

const userID = "507f1f77bcf86cd799439011"

type testRepository struct {
	createErr error
	byEmail   domain.User
	getErr    error
	findErr   error
	listErr   error
	updateErr error
	deleteErr error
}

func (r *testRepository) Create(_ context.Context, user domain.User) (domain.User, error) {
	if r.createErr != nil {
		return domain.User{}, r.createErr
	}
	user.ID = userID
	return user, nil
}

func (r *testRepository) FindByID(context.Context, string) (domain.User, error) {
	if r.getErr != nil {
		return domain.User{}, r.getErr
	}
	return domain.User{ID: userID, Name: "Alice", Email: "alice@example.com"}, nil
}

func (r *testRepository) FindByEmail(context.Context, string) (domain.User, error) {
	if r.findErr != nil {
		return domain.User{}, r.findErr
	}
	if r.byEmail.ID != "" {
		return r.byEmail, nil
	}
	return domain.User{}, application.ErrNotFound
}

func (r *testRepository) List(context.Context) ([]domain.User, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	return []domain.User{{ID: userID, Name: "Alice", Email: "alice@example.com"}}, nil
}

func (r *testRepository) Update(_ context.Context, _ string, input domain.UpdateUserInput) (domain.User, error) {
	if r.updateErr != nil {
		return domain.User{}, r.updateErr
	}
	user := domain.User{ID: userID, Name: "Alice", Email: "alice@example.com"}
	if input.Name != nil {
		user.Name = *input.Name
	}
	if input.Email != nil {
		user.Email = *input.Email
	}
	return user, nil
}

func (r *testRepository) Delete(context.Context, string) error { return r.deleteErr }

func newTestHandler(repository *testRepository) (http.Handler, string) {
	tokens := application.NewTokenService("access-secret", "refresh-secret", time.Hour, 7*24*time.Hour)
	users := application.NewUserService(repository)
	handler := NewHandler(users, application.NewAuthService(repository, tokens), tokens).Router()
	token, _ := tokens.Create(userID)
	return handler, token
}

func tokenForRole(t *testing.T, role domain.Role) string {
	t.Helper()
	tokens := application.NewTokenService("access-secret", "refresh-secret", time.Hour, 7*24*time.Hour)
	pair, err := tokens.CreatePairForRole("actor-1", role)
	if err != nil {
		t.Fatal(err)
	}
	return pair.AccessToken
}

func request(t *testing.T, handler http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	return response
}

func TestProtectedCRUDWithJWT(t *testing.T) {
	handler, token := newTestHandler(&testRepository{})
	cases := []struct {
		method string
		path   string
		body   string
		status int
	}{
		{http.MethodGet, "/api/v1/users", "", http.StatusOK},
		{http.MethodPost, "/api/v1/users", `{"name":"Bob","email":"bob@example.com","password":"password123"}`, http.StatusCreated},
		{http.MethodGet, "/api/v1/users/" + userID, "", http.StatusOK},
		{http.MethodPatch, "/api/v1/users/" + userID, `{"name":"Alice Smith"}`, http.StatusOK},
		{http.MethodDelete, "/api/v1/users/" + userID, "", http.StatusNoContent},
	}
	for _, test := range cases {
		response := request(t, handler, test.method, test.path, token, test.body)
		if response.Code != test.status {
			t.Errorf("%s %s: status = %d, want %d", test.method, test.path, response.Code, test.status)
		}
	}
}

func TestHTTPErrorMappingAndJWTMiddleware(t *testing.T) {
	handler, token := newTestHandler(&testRepository{createErr: application.ErrDuplicateEmail})
	if response := request(t, handler, http.MethodGet, "/api/v1/users", "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
	if response := request(t, handler, http.MethodPost, "/api/v1/users", token, `{"name":"Bob","email":"bob@example.com","password":"password123"}`); response.Code != http.StatusConflict {
		t.Fatalf("duplicate email status = %d, want %d", response.Code, http.StatusConflict)
	}
	if response := request(t, handler, http.MethodGet, "/api/v1/users/not-an-id", token, ""); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid ID status = %d, want %d", response.Code, http.StatusBadRequest)
	}

	handler, token = newTestHandler(&testRepository{getErr: application.ErrNotFound, listErr: errors.New("database unavailable")})
	if response := request(t, handler, http.MethodGet, "/api/v1/users/"+userID, token, ""); response.Code != http.StatusNotFound {
		t.Fatalf("not found status = %d, want %d", response.Code, http.StatusNotFound)
	}
	if response := request(t, handler, http.MethodGet, "/api/v1/users", token, ""); response.Code != http.StatusInternalServerError {
		t.Fatalf("database error status = %d, want %d", response.Code, http.StatusInternalServerError)
	}

	handler, token = newTestHandler(&testRepository{updateErr: application.ErrDuplicateEmail, deleteErr: application.ErrNotFound})
	if response := request(t, handler, http.MethodPatch, "/api/v1/users/"+userID, token, `{"name":"Alice Smith"}`); response.Code != http.StatusConflict {
		t.Fatalf("update duplicate status = %d, want %d", response.Code, http.StatusConflict)
	}
	if response := request(t, handler, http.MethodDelete, "/api/v1/users/"+userID, token, ""); response.Code != http.StatusNotFound {
		t.Fatalf("delete not found status = %d, want %d", response.Code, http.StatusNotFound)
	}
	if response := request(t, handler, http.MethodPatch, "/api/v1/users/"+userID, token, `{}`); response.Code != http.StatusBadRequest {
		t.Fatalf("empty update status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	if response := request(t, handler, http.MethodPut, "/api/v1/users", token, ""); response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("unsupported collection method status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
	}
	if response := request(t, handler, http.MethodPut, "/api/v1/users/"+userID, token, ""); response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("unsupported resource method status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
	}
}

func TestRoleBasedUpdateAuthorization(t *testing.T) {
	repository := &testRepository{}
	tokens := application.NewTokenService("access-secret", "refresh-secret", time.Hour, 7*24*time.Hour)
	users := application.NewUserService(repository)
	handler := NewHandler(users, application.NewAuthService(repository, tokens), tokens).Router()

	otherUserID := "507f1f77bcf86cd799439012"
	userToken, err := tokens.Create(userID)
	if err != nil {
		t.Fatal(err)
	}
	if response := request(t, handler, http.MethodPatch, "/api/v1/users/"+otherUserID, userToken, `{"name":"Bob"}`); response.Code != http.StatusForbidden {
		t.Fatalf("user editing another user status = %d, want %d", response.Code, http.StatusForbidden)
	}

	adminToken := tokenForRole(t, domain.RoleAdmin)
	if response := request(t, handler, http.MethodPatch, "/api/v1/users/"+otherUserID, adminToken, `{"name":"Bob"}`); response.Code != http.StatusOK {
		t.Fatalf("admin editing another user status = %d, want %d", response.Code, http.StatusOK)
	}
	if response := request(t, handler, http.MethodPost, "/api/v1/users", userToken, `{"name":"Admin","email":"admin@example.com","password":"password123","role":"admin"}`); response.Code != http.StatusForbidden {
		t.Fatalf("user creating admin status = %d, want %d", response.Code, http.StatusForbidden)
	}
	if response := request(t, handler, http.MethodPost, "/api/v1/users", adminToken, `{"name":"Admin","email":"admin@example.com","password":"password123","role":"admin"}`); response.Code != http.StatusCreated {
		t.Fatalf("admin creating admin status = %d, want %d", response.Code, http.StatusCreated)
	}
}

func TestPublicRoutes(t *testing.T) {
	handler, _ := newTestHandler(&testRepository{})
	for _, path := range []string{"/healthz", "/swagger/", "/swagger/openapi.yaml"} {
		response := request(t, handler, http.MethodGet, path, "", "")
		if response.Code != http.StatusOK {
			t.Errorf("GET %s: status = %d, want %d", path, response.Code, http.StatusOK)
		}
	}
}

func TestAuthHTTPRoutes(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repository := &testRepository{byEmail: domain.User{ID: "actor-1", PasswordHash: string(hash)}}
	tokens := application.NewTokenService("access-secret", "refresh-secret", time.Hour, 24*time.Hour)
	handler := NewHandler(application.NewUserService(repository), application.NewAuthService(repository, tokens), tokens).Router()

	if response := request(t, handler, http.MethodPost, "/api/v1/auth/register", "", `{"name":"Bob","email":"bob@example.com","password":"password123"}`); response.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want %d", response.Code, http.StatusCreated)
	}
	response := request(t, handler, http.MethodPost, "/api/v1/auth/login", "", `{"email":"alice@example.com","password":"password123"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d", response.Code, http.StatusOK)
	}
	var body tokenResponseBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if body.Token == "" || body.RefreshToken == "" {
		t.Fatalf("login response missing token pair: %#v", body)
	}
	if _, err := tokens.Validate(body.Token); err != nil {
		t.Fatalf("access token validation error = %v", err)
	}
	if _, err := tokens.ValidateRefresh(body.RefreshToken); err != nil {
		t.Fatalf("refresh token validation error = %v", err)
	}
	if response := request(t, handler, http.MethodPost, "/api/v1/auth/login", "", `{"email":"alice@example.com","password":"wrong"}`); response.Code != http.StatusUnauthorized {
		t.Fatalf("invalid login status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
	if response := request(t, handler, http.MethodPost, "/api/v1/auth/login", "", `{`); response.Code != http.StatusBadRequest {
		t.Fatalf("malformed login status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	if response := request(t, handler, http.MethodPost, "/api/v1/auth/register", "", `{"name":"Bob"}`); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid register status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	if response := request(t, handler, http.MethodPost, "/api/v1/auth/register", "", `{"name":"Admin","email":"admin@example.com","password":"password123","role":"admin"}`); response.Code != http.StatusBadRequest {
		t.Fatalf("register role escalation status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestRefreshTokenEndpoint(t *testing.T) {
	tokens := application.NewTokenService("access-secret", "refresh-secret", time.Hour, 24*time.Hour)
	users := application.NewUserService(&testRepository{})
	handler := NewHandler(users, application.NewAuthService(&testRepository{}, tokens), tokens).Router()
	pair, err := tokens.CreatePair("actor-1")
	if err != nil {
		t.Fatal(err)
	}

	response := request(t, handler, http.MethodPost, "/api/v1/auth/refresh", "", `{"refresh_token":"`+pair.RefreshToken+`"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, want %d", response.Code, http.StatusOK)
	}
	var body struct {
		Token        string `json:"token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode refresh response: %v", err)
	}
	if body.Token == "" || body.RefreshToken == "" {
		t.Fatalf("refresh response missing tokens: %#v", body)
	}
	if _, err := tokens.Validate(body.Token); err != nil {
		t.Fatalf("new access token validation error = %v", err)
	}
	if response := request(t, handler, http.MethodGet, "/api/v1/users", pair.RefreshToken, ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("refresh token protected-route status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestRefreshTokenEndpointRejectsInvalidRequests(t *testing.T) {
	handler, _ := newTestHandler(&testRepository{})
	if response := request(t, handler, http.MethodPost, "/api/v1/auth/refresh", "", `{`); response.Code != http.StatusBadRequest {
		t.Fatalf("malformed refresh status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	if response := request(t, handler, http.MethodPost, "/api/v1/auth/refresh", "", `{}`); response.Code != http.StatusUnauthorized {
		t.Fatalf("missing refresh token status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
	if response := request(t, handler, http.MethodPost, "/api/v1/auth/refresh", "", `{"refresh_token":"not-a-jwt"}`); response.Code != http.StatusUnauthorized {
		t.Fatalf("invalid refresh token status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
	expired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":        "actor-1",
		"exp":        time.Now().Add(-time.Hour).Unix(),
		"token_type": "refresh",
	}).SignedString([]byte("refresh-secret"))
	if err != nil {
		t.Fatal(err)
	}
	if response := request(t, handler, http.MethodPost, "/api/v1/auth/refresh", "", `{"refresh_token":"`+expired+`"}`); response.Code != http.StatusUnauthorized {
		t.Fatalf("expired refresh token status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}
