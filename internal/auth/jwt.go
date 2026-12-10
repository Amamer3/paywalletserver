package auth

import (
	"fmt"
	"time" 

	"github.com/golang-jwt/jwt/v5"
	"paywallet/internal/store"
)

type AccessClaims struct {
	Role string `json:"role"`
	Typ  string `json:"typ"`
	jwt.RegisteredClaims
}

type PreAuthClaims struct {
	Typ string `json:"typ"`
	jwt.RegisteredClaims
}

func SignAccessToken(secret string, expires time.Duration, userID string, role store.Role) (string, error) {
	claims := AccessClaims{
		Role: string(role),
		Typ:  "access",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(expires)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString([]byte(secret))
}

func SignPreAuthToken(secret string, expires time.Duration, userID string) (string, error) {
	claims := PreAuthClaims{
		Typ: "pre_auth",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(expires)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString([]byte(secret))
}

func VerifyAccessToken(secret, tokenStr string) (*AccessClaims, error) {
	t, err := jwt.ParseWithClaims(tokenStr, &AccessClaims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := t.Claims.(*AccessClaims)
	if !ok || !t.Valid || claims.Typ != "access" {
		return nil, fmt.Errorf("invalid token type")
	}
	return claims, nil
}

func VerifyPreAuthToken(secret, tokenStr string) (*PreAuthClaims, error) {
	t, err := jwt.ParseWithClaims(tokenStr, &PreAuthClaims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := t.Claims.(*PreAuthClaims)
	if !ok || !t.Valid || claims.Typ != "pre_auth" {
		return nil, fmt.Errorf("invalid token type")
	}
	return claims, nil
}
