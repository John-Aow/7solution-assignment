package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"usermanagement/internal/domain"
	"usermanagement/internal/ports"
)

type TokenService struct {
	accessSecret    []byte
	refreshSecret   []byte
	duration        time.Duration
	refreshDuration time.Duration
	now             func() time.Time
}

func NewTokenService(accessSecret, refreshSecret string, duration, refreshDuration time.Duration) *TokenService {
	return &TokenService{
		accessSecret:    []byte(accessSecret),
		refreshSecret:   []byte(refreshSecret),
		duration:        duration,
		refreshDuration: refreshDuration,
		now:             time.Now,
	}
}

type tokenClaims struct {
	jwt.RegisteredClaims
	TokenType string      `json:"token_type,omitempty"`
	Role      domain.Role `json:"role,omitempty"`
}

type Principal struct {
	Subject string
	Role    domain.Role
}

type TokenPair struct {
	AccessToken  string
	RefreshToken string
}

func (s *TokenService) Create(userID string) (string, error) {
	now := s.now().UTC()
	return s.sign(userID, domain.RoleUser, "access", now, s.duration, s.accessSecret)
}

func (s *TokenService) CreatePair(userID string) (TokenPair, error) {
	return s.CreatePairForRole(userID, domain.RoleUser)
}

func (s *TokenService) CreatePairForRole(userID string, role domain.Role) (TokenPair, error) {
	if role == "" {
		role = domain.RoleUser
	}
	if !role.Valid() {
		return TokenPair{}, ErrInvalidCredentials
	}
	now := s.now().UTC()
	accessToken, err := s.sign(userID, role, "access", now, s.duration, s.accessSecret)
	if err != nil {
		return TokenPair{}, err
	}
	refreshToken, err := s.sign(userID, role, "refresh", now, s.refreshDuration, s.refreshSecret)
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{AccessToken: accessToken, RefreshToken: refreshToken}, nil
}

func (s *TokenService) sign(userID string, role domain.Role, tokenType string, now time.Time, duration time.Duration, secret []byte) (string, error) {
	claims := tokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(duration)),
		},
		TokenType: tokenType,
		Role:      role,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
}

func (s *TokenService) Validate(rawToken string) (string, error) {
	principal, err := s.ValidatePrincipal(rawToken)
	if err != nil {
		return "", err
	}
	return principal.Subject, nil
}

func (s *TokenService) ValidateRefresh(rawToken string) (string, error) {
	principal, err := s.ValidateRefreshPrincipal(rawToken)
	if err != nil {
		return "", err
	}
	return principal.Subject, nil
}

func (s *TokenService) ValidatePrincipal(rawToken string) (Principal, error) {
	return s.validate(rawToken, false)
}

func (s *TokenService) ValidateRefreshPrincipal(rawToken string) (Principal, error) {
	return s.validate(rawToken, true)
}

func (s *TokenService) validate(rawToken string, refreshOnly bool) (Principal, error) {
	secret := s.accessSecret
	if refreshOnly {
		secret = s.refreshSecret
	}
	claims := &tokenClaims{}
	token, err := jwt.ParseWithClaims(rawToken, claims, func(token *jwt.Token) (interface{}, error) {
		if token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method: %s", token.Method.Alg())
		}
		return secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithTimeFunc(s.now))
	if err != nil || !token.Valid {
		return Principal{}, ErrInvalidCredentials
	}
	if claims.ExpiresAt == nil || claims.Subject == "" {
		return Principal{}, ErrInvalidCredentials
	}
	role := claims.Role
	if role == "" {
		role = domain.RoleUser
	}
	if !role.Valid() {
		return Principal{}, ErrInvalidCredentials
	}
	if refreshOnly {
		if claims.TokenType != "refresh" {
			return Principal{}, ErrInvalidCredentials
		}
	} else if claims.TokenType != "access" {
		return Principal{}, ErrInvalidCredentials
	}
	return Principal{Subject: claims.Subject, Role: role}, nil
}

type AuthService struct {
	repository ports.UserCredentials
	tokens     *TokenService
}

func NewAuthService(repository ports.UserCredentials, tokens *TokenService) *AuthService {
	return &AuthService{repository: repository, tokens: tokens}
}

func (s *AuthService) Login(ctx context.Context, email, password string) (string, error) {
	pair, err := s.LoginTokens(ctx, email, password)
	if err != nil {
		return "", err
	}
	return pair.AccessToken, nil
}

func (s *AuthService) LoginTokens(ctx context.Context, email, password string) (TokenPair, error) {
	if email == "" || password == "" {
		return TokenPair{}, ErrInvalidCredentials
	}
	user, err := s.repository.FindByEmail(ctx, email)
	if err != nil {
		return TokenPair{}, ErrInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return TokenPair{}, ErrInvalidCredentials
	}
	pair, err := s.tokens.CreatePairForRole(user.ID, user.Role)
	if err != nil {
		return TokenPair{}, fmt.Errorf("create token pair: %w", err)
	}
	return pair, nil
}

func (s *AuthService) Refresh(refreshToken string) (TokenPair, error) {
	principal, err := s.tokens.ValidateRefreshPrincipal(refreshToken)
	if err != nil {
		return TokenPair{}, ErrInvalidCredentials
	}
	pair, err := s.tokens.CreatePairForRole(principal.Subject, principal.Role)
	if err != nil {
		return TokenPair{}, fmt.Errorf("create token pair: %w", err)
	}
	return pair, nil
}

func IsInvalidCredentials(err error) bool { return errors.Is(err, ErrInvalidCredentials) }
