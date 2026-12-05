package jwt

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	jwtv4 "github.com/golang-jwt/jwt/v4"
	"github.com/open-cmi/gobase/essential/webserver/auth"
	"github.com/open-cmi/gobase/pkg/ginparam"
)

type JWTClaims struct {
	ginparam.UserInfo
	jwtv4.RegisteredClaims
}

// ParseAuthTokenWithSecret parses and validates a HS256 JWT using the provided secret.
func ParseAuthTokenWithSecret(token string, secret []byte) (*JWTClaims, error) {
	if len(secret) == 0 {
		return nil, errors.New("jwt secret is not configured")
	}
	tokenClaims, err := jwtv4.ParseWithClaims(token, &JWTClaims{}, func(t *jwtv4.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwtv4.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return secret, nil
	}, jwtv4.WithValidMethods([]string{jwtv4.SigningMethodHS256.Alg()}))

	if err != nil {
		return nil, err
	}

	if tokenClaims != nil {
		if claims, ok := tokenClaims.Claims.(*JWTClaims); ok && tokenClaims.Valid {
			return claims, nil
		}
	}

	return nil, errors.New("invalid auth token")
}

// ParseAuthToken parses and validates a HS256 JWT using the configured auth secret.
func ParseAuthToken(token string) (*JWTClaims, error) {
	return ParseAuthTokenWithSecret(token, auth.GetJWTSecret())
}

// Generate signs a new short-lived HS256 JWT for the given UserInfo and TTL.
func Generate(info ginparam.UserInfo, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		return "", errors.New("ttl must be greater than 0")
	}
	secret := auth.GetJWTSecret()
	if len(secret) == 0 {
		return "", errors.New("jwt secret is not configured")
	}

	nowTime := time.Now()
	claims := JWTClaims{
		UserInfo: info,
		RegisteredClaims: jwtv4.RegisteredClaims{
			ExpiresAt: jwtv4.NewNumericDate(nowTime.Add(ttl)),
			IssuedAt:  jwtv4.NewNumericDate(nowTime),
			Issuer:    "gobase",
		},
	}

	token, err := jwtv4.NewWithClaims(jwtv4.SigningMethodHS256, claims).SignedString(secret)
	if err != nil {
		return "", err
	}
	return token, nil
}

// GenerateAuthToken signs a new HS256 JWT using the configured auth secret.
func GenerateAuthToken(username string, id string, email string, role string, status string, expireHour int) (string, error) {
	if expireHour <= 0 {
		return "", errors.New("expire_hour must be greater than 0")
	}
	return Generate(ginparam.UserInfo{
		UserID:   id,
		Username: username,
		Role:     role,
		Status:   status,
	}, time.Duration(expireHour)*time.Hour)
}

// Authenticator implements auth.Authenticator for Bearer JWTs.
type Authenticator struct{}

var _ auth.Authenticator = (*Authenticator)(nil)

// New returns a JWT auth.Authenticator.
func New() auth.Authenticator {
	return &Authenticator{}
}

// Authenticate extracts and verifies a Bearer JWT from the HTTP request.
func (a *Authenticator) Authenticate(r *http.Request) (*ginparam.UserInfo, error) {
	authHeader := r.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return nil, nil
	}
	raw := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	if raw == "" {
		return nil, nil
	}
	claims, err := ParseAuthToken(raw)
	if err != nil {
		return nil, err
	}
	return &claims.UserInfo, nil
}
