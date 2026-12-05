package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/open-cmi/gobase/essential/config"
	"github.com/open-cmi/gobase/essential/logger"
	"github.com/open-cmi/gobase/pkg/eyas"
)

const (
	envJWTSecret      = "GOBASE_JWT_SECRET"
	envSessionAuthKey = "GOBASE_SESSION_AUTH_KEY"
	envSessionEncKey  = "GOBASE_SESSION_ENC_KEY"

	legacyEnvJWTSecret      = "CMMNS_JWT_SECRET"
	legacyEnvSessionAuthKey = "CMMNS_SESSION_AUTH_KEY"
	legacyEnvSessionEncKey  = "CMMNS_SESSION_ENC_KEY"
)

type Config struct {
	JWTSecret           string `json:"jwt_secret,omitempty"`
	SessionAuthKey      string `json:"session_auth_key,omitempty"`
	SessionEncKey       string `json:"session_enc_key,omitempty"`
	SessionCookieSecure bool   `json:"session_cookie_secure,omitempty"`
}

type persistedSecrets struct {
	JWTSecret      string `json:"jwt_secret"`
	SessionAuthKey string `json:"session_auth_key"`
	SessionEncKey  string `json:"session_enc_key"`
}

var (
	gConf Config

	gSecretMu       sync.RWMutex
	gJWTSecret      []byte
	gSessionAuthKey []byte
	gSessionEncKey  []byte

	secretsFilePathFunc = defaultSecretsFilePath
)

func defaultSecretsFilePath() string {
	dataDir := eyas.GetDataDir()
	p := filepath.Join(dataDir, ".auth-secrets.json")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	legacy := filepath.Join(dataDir, ".cmmns-secrets.json")
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	return p
}

func Parse(mess json.RawMessage) error {
	return json.Unmarshal(mess, &gConf)
}

func Save() json.RawMessage {
	v, _ := json.Marshal(gConf)
	return v
}

// IsSessionCookieSecure reports whether session cookies should set the Secure flag.
func IsSessionCookieSecure() bool {
	return gConf.SessionCookieSecure
}

func deriveKey32(raw string) []byte {
	if len(raw) == 64 {
		if decoded, err := hex.DecodeString(raw); err == nil && len(decoded) == 32 {
			return decoded
		}
	}
	if len(raw) == 32 {
		return []byte(raw)
	}
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

func randomHex32() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func readPersistedSecrets(path string) persistedSecrets {
	var ps persistedSecrets
	data, err := os.ReadFile(path)
	if err != nil {
		return ps
	}
	_ = json.Unmarshal(data, &ps)
	return ps
}

func writePersistedSecrets(path string, ps persistedSecrets) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(ps, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".cmmns-secrets-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func ensureSecrets() (jwtKey, authKey, encKey []byte, err error) {
	gSecretMu.RLock()
	if len(gJWTSecret) > 0 && len(gSessionAuthKey) > 0 && len(gSessionEncKey) > 0 {
		j, a, e := gJWTSecret, gSessionAuthKey, gSessionEncKey
		gSecretMu.RUnlock()
		return j, a, e, nil
	}
	gSecretMu.RUnlock()

	gSecretMu.Lock()
	defer gSecretMu.Unlock()

	if len(gJWTSecret) > 0 && len(gSessionAuthKey) > 0 && len(gSessionEncKey) > 0 {
		return gJWTSecret, gSessionAuthKey, gSessionEncKey, nil
	}

	secPath := secretsFilePathFunc()
	ps := readPersistedSecrets(secPath)
	dirty := false

	resolve := func(envName, legacyEnvName, confVal string, persisted *string) (string, error) {
		if v := strings.TrimSpace(os.Getenv(envName)); v != "" {
			return v, nil
		}
		if v := strings.TrimSpace(os.Getenv(legacyEnvName)); v != "" {
			return v, nil
		}
		if v := strings.TrimSpace(confVal); v != "" {
			return v, nil
		}
		if v := strings.TrimSpace(*persisted); v != "" {
			return v, nil
		}
		generated, err := randomHex32()
		if err != nil {
			return "", err
		}
		*persisted = generated
		dirty = true
		return generated, nil
	}

	jwtRaw, err := resolve(envJWTSecret, legacyEnvJWTSecret, gConf.JWTSecret, &ps.JWTSecret)
	if err != nil {
		return nil, nil, nil, err
	}
	authRaw, err := resolve(envSessionAuthKey, legacyEnvSessionAuthKey, gConf.SessionAuthKey, &ps.SessionAuthKey)
	if err != nil {
		return nil, nil, nil, err
	}
	encRaw, err := resolve(envSessionEncKey, legacyEnvSessionEncKey, gConf.SessionEncKey, &ps.SessionEncKey)
	if err != nil {
		return nil, nil, nil, err
	}

	if dirty {
		if err := writePersistedSecrets(secPath, ps); err != nil {
			logger.Errorf("persist generated secrets to %s failed (using in-memory fallback): %s\n", secPath, err.Error())
		}
	}

	gJWTSecret = deriveKey32(jwtRaw)
	gSessionAuthKey = deriveKey32(authRaw)
	gSessionEncKey = deriveKey32(encRaw)
	return gJWTSecret, gSessionAuthKey, gSessionEncKey, nil
}

// GetJWTSecret returns the 32-byte JWT signing secret.
func GetJWTSecret() []byte {
	j, _, _, err := ensureSecrets()
	if err != nil {
		logger.Errorf("initialize JWT secret failed: %s\n", err.Error())
		return nil
	}
	return j
}

// GetSessionKeys returns the 32-byte session authentication and encryption keys.
func GetSessionKeys() (authKey, encKey []byte, err error) {
	_, authKey, encKey, err = ensureSecrets()
	return authKey, encKey, err
}

func init() {
	config.RegisterConfig("auth", Parse, Save)
}
