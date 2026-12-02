package services

import (
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/cermuel/outpost/model"
	"github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	Email       string
	WorkspaceId uuid.UUID
	Role        model.WorkspaceRole
	jwt.RegisteredClaims
}

type Identity struct {
	UserID      uuid.UUID
	Email       string
	WorkspaceId *uuid.UUID
	Role        *model.WorkspaceRole
}

type TokenService struct {
	secret    []byte
	issuer    string
	accessTTL time.Duration
}

func NewTokenService(secret string) *TokenService {
	return &TokenService{
		secret:    []byte(secret),
		issuer:    "go-shortener",
		accessTTL: 5 * time.Minute,
	}
}

var ErrInvalidToken = errors.New("invalid or expired token")

func (s *TokenService) IssueToken(email string, role model.WorkspaceRole, workspaceId uuid.UUID, id uuid.UUID) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(s.accessTTL)
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   id.String(),
			Issuer:    s.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
		Email:       email,
		WorkspaceId: workspaceId,
		Role:        role,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.secret)
	return signed, expiresAt, err
}

func (s *TokenService) ParseAccess(raw string) (Identity, error) {
	var claims Claims

	_, err := jwt.ParseWithClaims(raw, &claims,
		func(t *jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(s.issuer),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30*time.Second),
	)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return Identity{}, ErrInvalidToken
	}

	identity := Identity{
		UserID: userID,
		Email:  claims.Email,
	}

	if claims.WorkspaceId != uuid.Nil() {
		wsID := claims.WorkspaceId
		role := claims.Role
		identity.WorkspaceId = &wsID
		identity.Role = &role
	}

	return identity, nil
}
