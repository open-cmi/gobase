package session

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSessionInitCloseAndAuthenticator(t *testing.T) {
	Close()
	t.Cleanup(Close)

	t.Setenv("CMMNS_JWT_SECRET", "test-jwt-secret")
	t.Setenv("CMMNS_SESSION_AUTH_KEY", "test-auth-key")
	t.Setenv("CMMNS_SESSION_ENC_KEY", "test-enc-key")

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if _, err := Get(req); err == nil {
		t.Fatalf("expected error when session store is not initialized")
	}

	if err := Init(); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if memoryStore == nil || memoryStore.Options == nil {
		t.Fatalf("expected memoryStore to be initialized")
	}
	if !memoryStore.Options.HttpOnly || memoryStore.Options.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expected HttpOnly=true and SameSite=Lax, got %+v", memoryStore.Options)
	}

	// Unauthenticated request returns (nil, nil)
	u, err := New().Authenticate(req)
	if err != nil || u != nil {
		t.Fatalf("expected (nil, nil) for unauthenticated session, got (%+v, %v)", u, err)
	}

	Close()
	if memoryStore != nil {
		t.Fatalf("expected memoryStore to be nil after Close")
	}
}
