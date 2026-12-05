package auth

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func resetAuthConfigTestState(t *testing.T, secPath string) {
	t.Helper()
	origConf := gConf
	origFunc := secretsFilePathFunc

	gConf = Config{}
	secretsFilePathFunc = func() string { return secPath }

	gSecretMu.Lock()
	gJWTSecret = nil
	gSessionAuthKey = nil
	gSessionEncKey = nil
	gSecretMu.Unlock()

	t.Cleanup(func() {
		gConf = origConf
		secretsFilePathFunc = origFunc
		gSecretMu.Lock()
		gJWTSecret = nil
		gSessionAuthKey = nil
		gSessionEncKey = nil
		gSecretMu.Unlock()
	})
}

func TestDeriveKey32(t *testing.T) {
	hex64 := strings.Repeat("ab", 32)
	if got := deriveKey32(hex64); len(got) != 32 {
		t.Fatalf("expected 32 bytes for 64-char hex, got %d", len(got))
	}
	str32 := strings.Repeat("x", 32)
	if got := deriveKey32(str32); len(got) != 32 || !bytes.Equal(got, []byte(str32)) {
		t.Fatalf("expected exact 32 bytes for 32-char string")
	}
	if got := deriveKey32("short-secret"); len(got) != 32 {
		t.Fatalf("expected 32 bytes for arbitrary passphrase, got %d", len(got))
	}
}

func TestSecretPrecedenceAndPersistence(t *testing.T) {
	secPath := filepath.Join(t.TempDir(), ".cmmns-secrets.json")
	resetAuthConfigTestState(t, secPath)

	j1, a1, e1, err := ensureSecrets()
	if err != nil {
		t.Fatalf("ensureSecrets failed: %v", err)
	}
	if len(j1) != 32 || len(a1) != 32 || len(e1) != 32 {
		t.Fatalf("expected 32-byte keys, got %d/%d/%d", len(j1), len(a1), len(e1))
	}
	if _, err := os.Stat(secPath); err != nil {
		t.Fatalf("expected persisted secrets file at %s: %v", secPath, err)
	}

	gSecretMu.Lock()
	gJWTSecret, gSessionAuthKey, gSessionEncKey = nil, nil, nil
	gSecretMu.Unlock()

	j2, a2, e2, err := ensureSecrets()
	if err != nil {
		t.Fatalf("reload ensureSecrets failed: %v", err)
	}
	if !bytes.Equal(j1, j2) || !bytes.Equal(a1, a2) || !bytes.Equal(e1, e2) {
		t.Fatalf("expected persisted secrets to be reused across restarts")
	}

	gSecretMu.Lock()
	gJWTSecret, gSessionAuthKey, gSessionEncKey = nil, nil, nil
	gSecretMu.Unlock()
	gConf.JWTSecret = "config-jwt-secret"
	j3, _, _, err := ensureSecrets()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(j3, j1) {
		t.Fatalf("expected config jwt_secret to override persisted secret")
	}

	gSecretMu.Lock()
	gJWTSecret, gSessionAuthKey, gSessionEncKey = nil, nil, nil
	gSecretMu.Unlock()
	t.Setenv(envJWTSecret, "env-jwt-secret")
	j4, _, _, err := ensureSecrets()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(j4, j3) {
		t.Fatalf("expected env var to override config secret")
	}
}
