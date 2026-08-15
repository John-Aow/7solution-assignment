package httpadapter

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"usermanagement/internal/application"
	"usermanagement/internal/domain"
)

type Handler struct {
	users *application.UserService
	auth  *application.AuthService
	token *application.TokenService
}

func NewHandler(users *application.UserService, auth *application.AuthService, token *application.TokenService) *Handler {
	return &Handler{users: users, auth: auth, token: token}
}

func (h *Handler) Router() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /swagger/", swaggerUI)
	mux.HandleFunc("GET /swagger/openapi.yaml", openAPIDocument)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/v1/auth/register", h.register)
	mux.HandleFunc("POST /api/v1/auth/login", h.login)
	mux.HandleFunc("POST /api/v1/auth/refresh", h.refresh)
	mux.Handle("/api/v1/users", RequireJWT(h.token, http.HandlerFunc(h.usersCollection)))
	mux.Handle("/api/v1/users/", RequireJWT(h.token, http.HandlerFunc(h.userResource)))
	return mux
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var publicInput struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &publicInput) {
		return
	}
	user, err := h.users.Create(r.Context(), domain.CreateUserInput{
		Name: publicInput.Name, Email: publicInput.Email, Password: publicInput.Password, Role: domain.RoleUser,
	})
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	pair, err := h.auth.LoginTokens(r.Context(), input.Email, input.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid email or password")
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse(pair))
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	var input struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	pair, err := h.auth.Refresh(input.RefreshToken)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "invalid or expired refresh token")
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse(pair))
}

type tokenResponseBody struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
}

func tokenResponse(pair application.TokenPair) tokenResponseBody {
	return tokenResponseBody{Token: pair.AccessToken, RefreshToken: pair.RefreshToken}
}

func (h *Handler) usersCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		input, ok := decodeCreateInput(w, r)
		if !ok {
			return
		}
		principal, ok := principalFromContext(r.Context())
		if !ok || (input.Role == domain.RoleAdmin && principal.Role != domain.RoleAdmin) {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "only an admin can create an admin user")
			return
		}
		user, err := h.users.Create(r.Context(), input)
		if err != nil {
			h.writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, user)
	case http.MethodGet:
		users, err := h.users.List(r.Context())
		if err != nil {
			h.writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, users)
	default:
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
	}
}

func (h *Handler) userResource(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/v1/users/")
	if id == "" || strings.Contains(id, "/") {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "not found")
		return
	}
	switch r.Method {
	case http.MethodGet:
		user, err := h.users.Get(r.Context(), id)
		if err != nil {
			h.writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, user)
	case http.MethodPatch:
		principal, ok := principalFromContext(r.Context())
		if !ok || (principal.Role != domain.RoleAdmin && principal.Subject != id) {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "you can only edit your own user profile")
			return
		}
		var input domain.UpdateUserInput
		if !decodeJSON(w, r, &input) {
			return
		}
		user, err := h.users.Update(r.Context(), id, input)
		if err != nil {
			h.writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, user)
	case http.MethodDelete:
		if err := h.users.Delete(r.Context(), id); err != nil {
			h.writeServiceError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
	}
}

func decodeCreateInput(w http.ResponseWriter, r *http.Request) (domain.CreateUserInput, bool) {
	var input domain.CreateUserInput
	if !decodeJSON(w, r, &input) {
		return domain.CreateUserInput{}, false
	}
	return input, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "request body must contain one JSON object")
		return false
	}
	return true
}

func (h *Handler) writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case application.IsValidationError(err):
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", message(err))
	case errors.Is(err, application.ErrDuplicateEmail):
		writeError(w, http.StatusConflict, "DUPLICATE_EMAIL", "email already exists")
	case errors.Is(err, application.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
	default:
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
	}
}

func message(err error) string {
	parts := strings.SplitN(err.Error(), ": ", 2)
	if len(parts) == 2 {
		return parts[1]
	}
	return err.Error()
}
