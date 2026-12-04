package redistore

import (
	"encoding/base64"
	"encoding/gob"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gomodule/redigo/redis"
	"github.com/gorilla/sessions"
)

type FlashMessage struct {
	Type    int
	Message string
}

func init() {
	gob.Register(FlashMessage{})
}

func newTestStore(t *testing.T, addr string) *RediStore {
	t.Helper()
	store, err := NewRediStore(10, "tcp", addr, "", []byte("secret-key"))
	if err != nil {
		t.Fatalf("NewRediStore failed: %v", err)
	}
	t.Cleanup(func() {
		_ = store.Close()
	})
	return store
}

func mustSetCookie(t *testing.T, rsp *httptest.ResponseRecorder) string {
	t.Helper()
	cookies := rsp.Header()["Set-Cookie"]
	if len(cookies) != 1 {
		t.Fatalf("expected 1 Set-Cookie header, got %d: %v", len(cookies), rsp.Header())
	}
	return cookies[0]
}

func TestRediStore_SaveLoadDelete(t *testing.T) {
	mr := miniredis.RunT(t)
	store := newTestStore(t, mr.Addr())

	// Request 1: create session, add values and flashes, save.
	req1 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	rsp1 := httptest.NewRecorder()
	session, err := store.Get(req1, "session-key")
	if err != nil {
		t.Fatalf("Error getting session: %v", err)
	}
	if flashes := session.Flashes(); len(flashes) != 0 {
		t.Errorf("Expected empty flashes; Got %v", flashes)
	}

	session.AddFlash("foo")
	session.AddFlash("bar")
	session.AddFlash("baz", "custom_key")
	session.Values["user"] = "alice"

	if err = sessions.Save(req1, rsp1); err != nil {
		t.Fatalf("Error saving session: %v", err)
	}
	cookie := mustSetCookie(t, rsp1)
	if !mr.Exists(session.ID) {
		t.Fatalf("expected session key %q to exist in redis", session.ID)
	}

	// Request 2: load session with cookie, verify values and flashes, then delete.
	req2 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	req2.Header.Add("Cookie", cookie)
	rsp2 := httptest.NewRecorder()
	session, err = store.Get(req2, "session-key")
	if err != nil {
		t.Fatalf("Error getting session: %v", err)
	}
	if session.IsNew {
		t.Errorf("Expected existing session (IsNew == false)")
	}
	if got := session.Values["user"]; got != "alice" {
		t.Errorf("Expected user=alice; Got %v", got)
	}

	flashes := session.Flashes()
	if len(flashes) != 2 || flashes[0] != "foo" || flashes[1] != "bar" {
		t.Fatalf("Expected [foo bar]; Got %v", flashes)
	}
	if flashes = session.Flashes(); len(flashes) != 0 {
		t.Errorf("Expected dumped flashes; Got %v", flashes)
	}

	flashes = session.Flashes("custom_key")
	if len(flashes) != 1 || flashes[0] != "baz" {
		t.Errorf("Expected [baz]; Got %v", flashes)
	}
	if flashes = session.Flashes("custom_key"); len(flashes) != 0 {
		t.Errorf("Expected dumped custom flashes; Got %v", flashes)
	}

	session.Options.MaxAge = -1
	if err = sessions.Save(req2, rsp2); err != nil {
		t.Fatalf("Error deleting session: %v", err)
	}
	if mr.Exists(session.ID) {
		t.Errorf("expected session key %q to be deleted from redis", session.ID)
	}

	// Request 3: old cookie should yield a new session.
	req3 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	req3.Header.Add("Cookie", cookie)
	session, err = store.Get(req3, "session-key")
	if err != nil {
		t.Fatalf("Error getting session after delete: %v", err)
	}
	if !session.IsNew {
		t.Errorf("Expected IsNew == true after deletion")
	}
}

func TestRediStore_GobCustomType(t *testing.T) {
	mr := miniredis.RunT(t)
	store := newTestStore(t, mr.Addr())

	req1 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	rsp1 := httptest.NewRecorder()
	session, err := store.Get(req1, "session-key")
	if err != nil {
		t.Fatalf("Error getting session: %v", err)
	}
	session.AddFlash(&FlashMessage{42, "foo"})
	if err = sessions.Save(req1, rsp1); err != nil {
		t.Fatalf("Error saving session: %v", err)
	}
	cookie := mustSetCookie(t, rsp1)
	sessionID := session.ID

	req2 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	req2.Header.Add("Cookie", cookie)
	session, err = store.Get(req2, "session-key")
	if err != nil {
		t.Fatalf("Error getting session: %v", err)
	}
	flashes := session.Flashes()
	if len(flashes) != 1 {
		t.Fatalf("Expected 1 flash; Got %v", flashes)
	}
	custom, ok := flashes[0].(FlashMessage)
	if !ok || custom.Type != 42 || custom.Message != "foo" {
		t.Errorf("Expected %#v, got %#v", FlashMessage{42, "foo"}, flashes[0])
	}

	// Corrupted gob payload should return an error on load.
	if err := mr.Set(sessionID, "not-valid-gob"); err != nil {
		t.Fatalf("mr.Set failed: %v", err)
	}
	req3 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	req3.Header.Add("Cookie", cookie)
	if _, err = store.Get(req3, "session-key"); err == nil {
		t.Errorf("Expected error for corrupted gob payload, got nil")
	}
}

func TestRediStore_JSONSerializer(t *testing.T) {
	mr := miniredis.RunT(t)
	store := newTestStore(t, mr.Addr())
	store.SetSerializer(JSONSerializer{})

	// Normal string key + flash save and load.
	req1 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	rsp1 := httptest.NewRecorder()
	session, err := store.Get(req1, "session-key")
	if err != nil {
		t.Fatalf("Error getting session: %v", err)
	}
	session.AddFlash("foo")
	session.Values["role"] = "admin"
	if err = sessions.Save(req1, rsp1); err != nil {
		t.Fatalf("Error saving session: %v", err)
	}
	cookie := mustSetCookie(t, rsp1)
	sessionID := session.ID

	req2 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	req2.Header.Add("Cookie", cookie)
	session, err = store.Get(req2, "session-key")
	if err != nil {
		t.Fatalf("Error getting session: %v", err)
	}
	if got := session.Values["role"]; got != "admin" {
		t.Errorf("Expected role=admin; Got %v", got)
	}
	flashes := session.Flashes()
	if len(flashes) != 1 || flashes[0] != "foo" {
		t.Errorf("Expected [foo]; Got %v", flashes)
	}

	// Non-string key should fail serialization.
	req3 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	rsp3 := httptest.NewRecorder()
	badSession, err := store.New(req3, "session-key")
	if err != nil {
		t.Fatalf("Error creating session: %v", err)
	}
	badSession.Values[123] = "bad"
	if err = badSession.Save(req3, rsp3); err == nil {
		t.Errorf("Expected error for non-string key in JSONSerializer, got nil")
	}

	// Corrupted JSON payload should return an error on load.
	if err := mr.Set(sessionID, "{bad-json"); err != nil {
		t.Fatalf("mr.Set failed: %v", err)
	}
	req4 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	req4.Header.Add("Cookie", cookie)
	if _, err = store.Get(req4, "session-key"); err == nil {
		t.Errorf("Expected error for corrupted JSON payload, got nil")
	}
}

func TestRediStore_MaxLength(t *testing.T) {
	mr := miniredis.RunT(t)
	store := newTestStore(t, mr.Addr())

	req := httptest.NewRequest("GET", "http://www.example.com", nil)
	w := httptest.NewRecorder()

	session, err := store.New(req, "my session")
	if err != nil {
		t.Fatalf("Error creating session: %v", err)
	}
	session.Values["big"] = make([]byte, base64.StdEncoding.DecodedLen(4096*2))

	if err = session.Save(req, w); err == nil {
		t.Fatal("expected an error exceeding default maxLength, got nil")
	}

	// Negative maxLength should be ignored.
	store.SetMaxLength(-1)
	if err = session.Save(req, w); err == nil {
		t.Fatal("expected an error when SetMaxLength(-1) is ignored, got nil")
	}

	store.SetMaxLength(4096 * 3)
	if err = session.Save(req, w); err != nil {
		t.Fatalf("failed to Save with increased maxLength: %v", err)
	}

	// 0 means no limit.
	store.SetMaxLength(0)
	if err = session.Save(req, w); err != nil {
		t.Fatalf("failed to Save with unlimited maxLength: %v", err)
	}
}

func TestRediStore_TTLAndDefaultMaxAge(t *testing.T) {
	t.Run("explicit MaxAge", func(t *testing.T) {
		mr := miniredis.RunT(t)
		store := newTestStore(t, mr.Addr())
		store.SetMaxAge(60)

		req1 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
		rsp1 := httptest.NewRecorder()
		session, err := store.Get(req1, "session-key")
		if err != nil {
			t.Fatalf("Error getting session: %v", err)
		}
		session.Values["k"] = "v"
		if err = sessions.Save(req1, rsp1); err != nil {
			t.Fatalf("Error saving session: %v", err)
		}
		cookie := mustSetCookie(t, rsp1)

		if ttl := mr.TTL(session.ID); ttl != 60*time.Second {
			t.Fatalf("Expected TTL 60s, got %v", ttl)
		}

		mr.FastForward(61 * time.Second)

		req2 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
		req2.Header.Add("Cookie", cookie)
		session2, err := store.Get(req2, "session-key")
		if err != nil {
			t.Fatalf("Error getting expired session: %v", err)
		}
		if !session2.IsNew {
			t.Errorf("Expected IsNew == true after TTL expiration")
		}
	})

	t.Run("zero MaxAge falls back to DefaultMaxAge", func(t *testing.T) {
		mr := miniredis.RunT(t)
		store := newTestStore(t, mr.Addr())
		store.DefaultMaxAge = 120

		req := httptest.NewRequest("GET", "http://localhost:8080/", nil)
		rsp := httptest.NewRecorder()
		session, err := store.Get(req, "session-key")
		if err != nil {
			t.Fatalf("Error getting session: %v", err)
		}
		session.Options.MaxAge = 0
		session.Values["k"] = "v"
		if err = sessions.Save(req, rsp); err != nil {
			t.Fatalf("Error saving session: %v", err)
		}

		if ttl := mr.TTL(session.ID); ttl != 120*time.Second {
			t.Fatalf("Expected TTL 120s from DefaultMaxAge, got %v", ttl)
		}
	})
}

func TestRediStore_WithDB(t *testing.T) {
	mr := miniredis.RunT(t)
	store, err := NewRediStoreWithDB(10, "tcp", mr.Addr(), "", "1", []byte("secret-key"))
	if err != nil {
		t.Fatalf("NewRediStoreWithDB failed: %v", err)
	}
	defer store.Close()

	req1 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	rsp1 := httptest.NewRecorder()
	session, err := store.Get(req1, "session-key")
	if err != nil {
		t.Fatalf("Error getting session: %v", err)
	}
	session.AddFlash("foo")
	if err = sessions.Save(req1, rsp1); err != nil {
		t.Fatalf("Error saving session: %v", err)
	}
	cookie := mustSetCookie(t, rsp1)

	if !mr.DB(1).Exists(session.ID) {
		t.Errorf("expected key %q to exist in DB 1", session.ID)
	}
	if mr.DB(0).Exists(session.ID) {
		t.Errorf("expected key %q NOT to exist in DB 0", session.ID)
	}

	req2 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	req2.Header.Add("Cookie", cookie)
	session2, err := store.Get(req2, "session-key")
	if err != nil {
		t.Fatalf("Error getting session: %v", err)
	}
	flashes := session2.Flashes()
	if len(flashes) != 1 || flashes[0] != "foo" {
		t.Errorf("Expected [foo]; Got %v", flashes)
	}
}

func TestRediStore_Auth(t *testing.T) {
	mr := miniredis.RunT(t)
	mr.RequireAuth("s3cr3t")

	if s, err := NewRediStore(10, "tcp", mr.Addr(), "", []byte("secret-key")); err == nil {
		_ = s.Close()
		t.Fatal("expected error with empty password, got nil")
	} else if s != nil {
		_ = s.Close()
	}

	if s, err := NewRediStore(10, "tcp", mr.Addr(), "wrong", []byte("secret-key")); err == nil {
		_ = s.Close()
		t.Fatal("expected error with wrong password, got nil")
	} else if s != nil {
		_ = s.Close()
	}

	store, err := NewRediStore(10, "tcp", mr.Addr(), "s3cr3t", []byte("secret-key"))
	if err != nil {
		t.Fatalf("expected NewRediStore with valid password to succeed, got: %v", err)
	}
	defer store.Close()

	req1 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	rsp1 := httptest.NewRecorder()
	session, err := store.Get(req1, "session-key")
	if err != nil {
		t.Fatalf("Error getting session: %v", err)
	}
	session.Values["authed"] = true
	if err = sessions.Save(req1, rsp1); err != nil {
		t.Fatalf("Error saving session: %v", err)
	}
	cookie := mustSetCookie(t, rsp1)

	req2 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	req2.Header.Add("Cookie", cookie)
	session2, err := store.Get(req2, "session-key")
	if err != nil {
		t.Fatalf("Error getting session: %v", err)
	}
	if session2.Values["authed"] != true {
		t.Errorf("Expected authed=true, got %v", session2.Values["authed"])
	}
}

func TestRediStore_DefaultKeyPairs(t *testing.T) {
	mr := miniredis.RunT(t)
	pool := &redis.Pool{
		MaxIdle: 5,
		Dial: func() (redis.Conn, error) {
			return redis.Dial("tcp", mr.Addr())
		},
	}
	store, err := NewRediStoreWithPool(pool)
	if err != nil {
		t.Fatalf("NewRediStoreWithPool failed: %v", err)
	}
	defer store.Close()

	req1 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	rsp1 := httptest.NewRecorder()
	session, err := store.Get(req1, "session-key")
	if err != nil {
		t.Fatalf("Error getting session: %v", err)
	}
	session.Values["hello"] = "world"
	if err = sessions.Save(req1, rsp1); err != nil {
		t.Fatalf("Error saving session: %v", err)
	}
	cookie := mustSetCookie(t, rsp1)

	req2 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	req2.Header.Add("Cookie", cookie)
	session2, err := store.Get(req2, "session-key")
	if err != nil {
		t.Fatalf("Error getting session: %v", err)
	}
	if session2.Values["hello"] != "world" {
		t.Errorf("Expected hello=world, got %v", session2.Values["hello"])
	}
}

func TestRediStore_InvalidCookie(t *testing.T) {
	mr := miniredis.RunT(t)
	storeA, err := NewRediStore(10, "tcp", mr.Addr(), "", []byte("secret-key-a"))
	if err != nil {
		t.Fatalf("NewRediStore A failed: %v", err)
	}
	defer storeA.Close()

	storeB, err := NewRediStore(10, "tcp", mr.Addr(), "", []byte("secret-key-b"))
	if err != nil {
		t.Fatalf("NewRediStore B failed: %v", err)
	}
	defer storeB.Close()

	req1 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	rsp1 := httptest.NewRecorder()
	sessionA, err := storeA.Get(req1, "session-key")
	if err != nil {
		t.Fatalf("Error getting session A: %v", err)
	}
	sessionA.Values["k"] = "v"
	if err = sessions.Save(req1, rsp1); err != nil {
		t.Fatalf("Error saving session A: %v", err)
	}
	cookie := mustSetCookie(t, rsp1)

	req2 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	req2.Header.Add("Cookie", cookie)
	sessionB, err := storeB.New(req2, "session-key")
	if err == nil {
		t.Errorf("Expected decode error with mismatched key pair, got nil")
	}
	if !sessionB.IsNew {
		t.Errorf("Expected IsNew == true on invalid cookie")
	}
}

func TestRediStore_PingAndConnError(t *testing.T) {
	mr := miniredis.RunT(t)
	store := newTestStore(t, mr.Addr())

	ok, err := store.ping()
	if err != nil {
		t.Errorf("Expected ping to succeed, got: %v", err)
	}
	if !ok {
		t.Error("Expected server to PONG")
	}

	// Unreachable port should fail NewRediStore and ping.
	mr2, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis.Run failed: %v", err)
	}
	closedAddr := mr2.Addr()
	mr2.Close()

	badStore, err := NewRediStore(10, "tcp", closedAddr, "", []byte("secret-key"))
	if badStore != nil {
		defer badStore.Close()
	}
	if err == nil {
		t.Error("Expected error connecting to closed port, got nil")
	}
	if _, pingErr := badStore.ping(); pingErr == nil {
		t.Error("Expected ping error on closed port, got nil")
	}

	// Mid-flight disconnect: save a session, close Redis, then verify Get and Save fail.
	req1 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	rsp1 := httptest.NewRecorder()
	session, err := store.Get(req1, "session-key")
	if err != nil {
		t.Fatalf("Error getting session: %v", err)
	}
	session.Values["k"] = "v"
	if err = sessions.Save(req1, rsp1); err != nil {
		t.Fatalf("Error saving session: %v", err)
	}
	cookie := mustSetCookie(t, rsp1)

	mr.Close()

	req2 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	req2.Header.Add("Cookie", cookie)
	if _, err = store.Get(req2, "session-key"); err == nil {
		t.Error("Expected error on Get after Redis closed, got nil")
	}

	req3 := httptest.NewRequest("GET", "http://localhost:8080/", nil)
	rsp3 := httptest.NewRecorder()
	newSess, _ := store.New(req3, "session-key")
	newSess.Values["k"] = "v"
	if err = store.Save(req3, rsp3, newSess); err == nil {
		t.Error("Expected error on Save after Redis closed, got nil")
	}
}

func ExampleRediStore() {
	// RedisStore
	store, err := NewRediStore(10, "tcp", ":6379", "", []byte("secret-key"))
	if err != nil {
		panic(err)
	}
	defer store.Close()
}
