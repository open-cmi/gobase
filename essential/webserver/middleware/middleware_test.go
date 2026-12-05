package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/open-cmi/gobase/essential/webserver/auth"
	authjwt "github.com/open-cmi/gobase/essential/webserver/auth/jwt"
	"github.com/open-cmi/gobase/pkg/ginparam"
)

type mockAuth struct {
	fn func(r *http.Request) (*ginparam.UserInfo, error)
}

func (m mockAuth) Authenticate(r *http.Request) (*ginparam.UserInfo, error) {
	return m.fn(r)
}

func TestAuthenticateMiddlewareOrderAndFallback(t *testing.T) {
	t.Setenv("CMMNS_JWT_SECRET", "test-jwt-secret-value")
	t.Setenv("CMMNS_SESSION_AUTH_KEY", "test-auth-key")
	t.Setenv("CMMNS_SESSION_ENC_KEY", "test-enc-key")

	jwtTok, err := authjwt.GenerateAuthToken("jwt-user", "u-jwt", "j@example.com", "admin", "active", 7)
	if err != nil {
		t.Fatal(err)
	}

	tokenAuth := mockAuth{fn: func(r *http.Request) (*ginparam.UserInfo, error) {
		if r.Header.Get("Authorization") == "Bearer cmmns_ok" {
			return &ginparam.UserInfo{UserID: "u-tok", Username: "token-user", Role: "admin"}, nil
		}
		if r.Header.Get("Authorization") == "Bearer cmmns_bad" {
			return nil, errors.New("bad token")
		}
		return nil, nil
	}}

	sessionAuth := mockAuth{fn: func(r *http.Request) (*ginparam.UserInfo, error) {
		if r.Header.Get("X-Test-Session") == "1" {
			return &ginparam.UserInfo{UserID: "u-sess", Username: "session-user", Role: "user"}, nil
		}
		return nil, nil
	}}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	AuthenticateMiddleware(r, tokenAuth, authjwt.New(), sessionAuth)
	r.GET("/whoami", func(c *gin.Context) {
		if u := ginparam.GetUserInfo(c); u != nil {
			c.String(http.StatusOK, u.Username)
			return
		}
		c.Status(http.StatusUnauthorized)
	})

	// 1. First authenticator wins
	req1 := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req1.Header.Set("Authorization", "Bearer cmmns_ok")
	req1.Header.Set("X-Test-Session", "1")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK || w1.Body.String() != "token-user" {
		t.Fatalf("expected token-user, got %d %q", w1.Code, w1.Body.String())
	}

	// 2. Falls through to JWT authenticator
	req2 := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req2.Header.Set("Authorization", "Bearer "+jwtTok)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK || w2.Body.String() != "jwt-user" {
		t.Fatalf("expected jwt-user, got %d %q", w2.Code, w2.Body.String())
	}

	// 3. Falls through to Session authenticator when token auth returns error
	req3 := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req3.Header.Set("Authorization", "Bearer cmmns_bad")
	req3.Header.Set("X-Test-Session", "1")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusOK || w3.Body.String() != "session-user" {
		t.Fatalf("expected session-user fallback, got %d %q", w3.Code, w3.Body.String())
	}

	// 4. Unauthenticated when none match
	var _ auth.Authenticator = tokenAuth
	req4 := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)
	if w4.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w4.Code)
	}
}
