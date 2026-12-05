package session

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gorilla/sessions"
	"github.com/open-cmi/gobase/essential/logger"
	"github.com/open-cmi/gobase/essential/rdb"
	"github.com/open-cmi/gobase/essential/webserver/auth"
	"github.com/open-cmi/gobase/initial"
	"github.com/open-cmi/gobase/pkg/ginparam"
	"github.com/open-cmi/gobase/pkg/memstore"
	"github.com/open-cmi/gobase/pkg/redistore"
)

const defaultSessionMaxAge = 3600 * 24

var (
	redisStore  *redistore.RediStore
	memoryStore *memstore.MemStore
)

// Get returns the Gorilla session for the given HTTP request.
func Get(r *http.Request) (*sessions.Session, error) {
	if redisStore != nil {
		return redisStore.Get(r, "koa")
	}
	if memoryStore != nil {
		return memoryStore.Get(r, "koa")
	}
	return nil, errors.New("session store not initialized")
}

func userMapToInfo(m map[string]interface{}) *ginparam.UserInfo {
	if m == nil {
		return nil
	}
	info := &ginparam.UserInfo{}
	if v, ok := m["id"].(string); ok {
		info.UserID = v
	}
	if v, ok := m["username"].(string); ok {
		info.Username = v
	}
	if v, ok := m["role"].(string); ok {
		info.Role = v
	}
	if v, ok := m["status"].(string); ok {
		info.Status = v
	}
	return info
}

// Authenticator implements auth.Authenticator for cookie sessions.
type Authenticator struct{}

var _ auth.Authenticator = (*Authenticator)(nil)

// New returns a session-based auth.Authenticator.
func New() auth.Authenticator {
	return &Authenticator{}
}

// Authenticate extracts UserInfo from the request's session cookie.
func (a *Authenticator) Authenticate(r *http.Request) (*ginparam.UserInfo, error) {
	sess, err := Get(r)
	if err != nil {
		return nil, err
	}
	user, ok := sess.Values["user"]
	if !ok {
		return nil, nil
	}
	switch u := user.(type) {
	case *ginparam.UserInfo:
		return u, nil
	case ginparam.UserInfo:
		return &u, nil
	case map[string]interface{}:
		return userMapToInfo(u), nil
	default:
		return nil, nil
	}
}

// Init initializes the session store (Redis if available, otherwise in-memory).
func Init() error {
	authKey, encKey, err := auth.GetSessionKeys()
	if err != nil {
		return err
	}

	if rdb.GetClient(0) != nil {
		rdbConf := rdb.GetConf()
		host := fmt.Sprintf("%s:%d", rdbConf.Host, rdbConf.Port)
		redisStore, err = redistore.NewRediStoreWithDB(100, "tcp", host, rdbConf.Password, "2", authKey, encKey)
		if err != nil {
			logger.Errorf("create redis store failed: %s\n", err.Error())
			return err
		}

		redisStore.SetSerializer(redistore.JSONSerializer{})
		redisStore.SetMaxAge(defaultSessionMaxAge)
		if redisStore.Options != nil {
			redisStore.Options.HttpOnly = true
			redisStore.Options.SameSite = http.SameSiteLaxMode
			redisStore.Options.Secure = auth.IsSessionCookieSecure()
		}
		return nil
	}

	memoryStore = memstore.NewMemStore(authKey, encKey)
	memoryStore.MaxAge(defaultSessionMaxAge)
	if memoryStore.Options != nil {
		memoryStore.Options.HttpOnly = true
		memoryStore.Options.SameSite = http.SameSiteLaxMode
		memoryStore.Options.Secure = auth.IsSessionCookieSecure()
	}
	return nil
}

// Close shuts down the active session store.
func Close() {
	if redisStore != nil {
		_ = redisStore.Close()
		redisStore = nil
	}
	if memoryStore != nil {
		memoryStore.Close()
		memoryStore = nil
	}
}

func init() {
	initial.RegisterWithFini("auth-session", initial.PhaseDefault, Init, Close)
}
