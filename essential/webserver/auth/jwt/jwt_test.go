package jwt

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	jwtv4 "github.com/golang-jwt/jwt/v4"
	"github.com/open-cmi/gobase/pkg/ginparam"
)

func TestGenerateAndParseAuthToken(t *testing.T) {
	t.Setenv("CMMNS_JWT_SECRET", "test-jwt-secret-value")
	t.Setenv("CMMNS_SESSION_AUTH_KEY", "test-auth-key")
	t.Setenv("CMMNS_SESSION_ENC_KEY", "test-enc-key")

	if _, err := Generate(ginparam.UserInfo{Username: "alice"}, 0); err == nil {
		t.Fatalf("expected error for ttl <= 0")
	}

	shortTok, err := Generate(ginparam.UserInfo{UserID: "u-1", Username: "alice", Role: "admin"}, 15*time.Minute)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if claims, err := ParseAuthToken(shortTok); err != nil || claims.Username != "alice" {
		t.Fatalf("ParseAuthToken(shortTok) failed: %v", err)
	}

	if _, err := GenerateAuthToken("alice", "u-1", "alice@example.com", "admin", "active", 0); err == nil {
		t.Fatalf("expected error for expireDay <= 0")
	}

	tok, err := GenerateAuthToken("alice", "u-1", "alice@example.com", "admin", "active", 7)
	if err != nil {
		t.Fatalf("GenerateAuthToken failed: %v", err)
	}

	claims, err := ParseAuthToken(tok)
	if err != nil {
		t.Fatalf("ParseAuthToken failed: %v", err)
	}
	if claims.Username != "alice" || claims.Role != "admin" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	// Reject alg=none
	parts := strings.Split(tok, ".")
	noneHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	noneTok := noneHeader + "." + parts[1] + "."
	if _, err := ParseAuthToken(noneTok); err == nil {
		t.Fatalf("expected alg=none token to be rejected")
	}

	// Reject token signed with legacy "gobase"
	legacyClaims := JWTClaims{
		UserInfo: ginparam.UserInfo{Username: "attacker", Role: "admin"},
		RegisteredClaims: jwtv4.RegisteredClaims{
			ExpiresAt: jwtv4.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	legacyTok, err := jwtv4.NewWithClaims(jwtv4.SigningMethodHS256, legacyClaims).SignedString([]byte("gobase"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseAuthToken(legacyTok); err == nil {
		t.Fatalf("expected forged 'gobase' token to be rejected")
	}
}
