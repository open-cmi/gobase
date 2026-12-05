package ginparam

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestUserInfo(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("nil context", func(t *testing.T) {
		SetUserInfo(nil, &UserInfo{UserID: "1"})
		if got := GetUserInfo(nil); got != nil {
			t.Fatalf("expected nil, got %+v", got)
		}
	})

	t.Run("missing key", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		if got := GetUserInfo(c); got != nil {
			t.Fatalf("expected nil, got %+v", got)
		}
	})

	t.Run("pointer round-trip", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)

		want := &UserInfo{
			UserID:   "u-123",
			Username: "alice",
			Role:     "admin",
			Status:   "online",
			Extra:    map[string]interface{}{"tenant": "t1", "email": "123@123.com"},
		}
		SetUserInfo(c, want)

		got := GetUserInfo(c)
		if got == nil {
			t.Fatal("expected non-nil UserInfo")
		}
		if got.UserID != want.UserID || got.Username != want.Username ||
			got.Role != want.Role || got.Status != want.Status || got.Extra["tenant"] != "t1" || got.Extra["email"] != "123@123.com" {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("value type fallback", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)

		c.Set(userInfoKey, UserInfo{
			UserID:   "u-456",
			Username: "bob",
			Role:     "user",
		})

		got := GetUserInfo(c)
		if got == nil {
			t.Fatal("expected non-nil UserInfo")
		}
		if got.UserID != "u-456" || got.Username != "bob" || got.Role != "user" {
			t.Fatalf("unexpected info: %+v", got)
		}
	})
}
