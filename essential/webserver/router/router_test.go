package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/open-cmi/gobase/essential/webserver"
	"github.com/open-cmi/gobase/pkg/ginparam"
)

func resetRouterState(t *testing.T) {
	t.Helper()
	registeredAPIs = nil
	origCheckers := append([]PermChecker(nil), permCheckers...)
	origMode := permMode
	permCheckers = nil
	permMode = PermModeAll
	t.Cleanup(func() {
		permCheckers = origCheckers
		permMode = origMode
	})
}

func stubPermChecker(permsByRole map[string]map[string]bool) {
	SetPermChecker(PermModeAll, func(user *ginparam.UserInfo, perms ...string) bool {
		if user == nil {
			return false
		}
		if user.Role == "admin" || len(perms) == 0 {
			return true
		}
		allowed := permsByRole[user.Role]
		for _, p := range perms {
			if allowed[p] {
				return true
			}
		}
		return false
	})
}

func setupTestEngine(optionAuth bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		if role := c.GetHeader("X-Test-Role"); role != "" {
			ginparam.SetUserInfo(c, &ginparam.UserInfo{
				UserID:   "u-1",
				Username: "tester",
				Role:     role,
			})
		}
		c.Next()
	})

	okHandler := func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	}

	g := Group("/api/test/v1")
	_ = g.UnauthAPI(http.MethodGet, "/unauth", okHandler)
	_ = g.OptionAuthAPI(http.MethodPost, "/opt", okHandler, "mod:write")
	_ = g.MustAuthAPI(http.MethodDelete, "/must", okHandler, "mod:delete")

	InitRouters(e, optionAuth)
	return e
}

func doReq(e *gin.Engine, method, path, role string) int {
	req := httptest.NewRequest(method, path, nil)
	if role != "" {
		req.Header.Set("X-Test-Role", role)
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w.Code
}

func TestDirectFullPathAndGroupJoining(t *testing.T) {
	resetRouterState(t)
	stubPermChecker(map[string]map[string]bool{
		"editor": {"mod:write": true, "mod:delete": true},
	})

	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		if role := c.GetHeader("X-Test-Role"); role != "" {
			ginparam.SetUserInfo(c, &ginparam.UserInfo{
				UserID:   "u-1",
				Username: "tester",
				Role:     role,
			})
		}
		c.Next()
	})

	okHandler := func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	}

	// Direct full-path registration without Group
	_ = UnauthAPI(http.MethodGet, "/api/direct/unauth", okHandler)
	_ = OptionAuthAPI(http.MethodPost, "/api/direct/opt", okHandler, "mod:write")
	_ = MustAuthAPI(http.MethodDelete, "/api/direct/must", okHandler, "mod:delete")

	// Group path joining edge cases (trailing slashes, params, nested groups)
	_ = Group("/api/wac/v1/").UnauthAPI(http.MethodGet, "/", okHandler)
	_ = Group("/api/portal/v1").UnauthAPI(http.MethodGet, "/", okHandler)
	_ = Group("/api/captcha/v1").UnauthAPI(http.MethodGet, "/:id", okHandler)
	_ = Group("/api").Group("/v2").UnauthAPI(http.MethodGet, "/items/", okHandler)

	InitRouters(e, true)

	if code := doReq(e, http.MethodGet, "/api/direct/unauth", ""); code != http.StatusOK {
		t.Fatalf("direct unauth expected 200, got %d", code)
	}
	if code := doReq(e, http.MethodPost, "/api/direct/opt", "editor"); code != http.StatusOK {
		t.Fatalf("direct opt expected 200, got %d", code)
	}
	if code := doReq(e, http.MethodDelete, "/api/direct/must", ""); code != http.StatusUnauthorized {
		t.Fatalf("direct must expected 401, got %d", code)
	}
	if code := doReq(e, http.MethodGet, "/api/wac/v1/", ""); code != http.StatusOK {
		t.Fatalf("wac trailing slash expected 200, got %d", code)
	}
	if code := doReq(e, http.MethodGet, "/api/portal/v1/", ""); code != http.StatusOK {
		t.Fatalf("portal trailing slash expected 200, got %d", code)
	}
	if code := doReq(e, http.MethodGet, "/api/captcha/v1/abc", ""); code != http.StatusOK {
		t.Fatalf("captcha param expected 200, got %d", code)
	}
	if code := doReq(e, http.MethodGet, "/api/v2/items/", ""); code != http.StatusOK {
		t.Fatalf("nested group expected 200, got %d", code)
	}
}

func TestInitRouters_OptionAuthEnabled(t *testing.T) {
	resetRouterState(t)
	stubPermChecker(map[string]map[string]bool{
		"viewer": {"mod:view": true},
		"editor": {"mod:write": true, "mod:delete": true},
	})
	e := setupTestEngine(true)

	if code := doReq(e, http.MethodGet, "/api/test/v1/unauth", ""); code != http.StatusOK {
		t.Fatalf("unauth expected 200, got %d", code)
	}

	if code := doReq(e, http.MethodPost, "/api/test/v1/opt", ""); code != http.StatusUnauthorized {
		t.Fatalf("opt without user expected 401, got %d", code)
	}
	if code := doReq(e, http.MethodPost, "/api/test/v1/opt", "viewer"); code != http.StatusForbidden {
		t.Fatalf("opt with viewer expected 403, got %d", code)
	}
	if code := doReq(e, http.MethodPost, "/api/test/v1/opt", "editor"); code != http.StatusOK {
		t.Fatalf("opt with editor expected 200, got %d", code)
	}
	if code := doReq(e, http.MethodPost, "/api/test/v1/opt", "admin"); code != http.StatusOK {
		t.Fatalf("opt with admin expected 200, got %d", code)
	}

	if code := doReq(e, http.MethodDelete, "/api/test/v1/must", ""); code != http.StatusUnauthorized {
		t.Fatalf("must without user expected 401, got %d", code)
	}
	if code := doReq(e, http.MethodDelete, "/api/test/v1/must", "viewer"); code != http.StatusForbidden {
		t.Fatalf("must with viewer expected 403, got %d", code)
	}
	if code := doReq(e, http.MethodDelete, "/api/test/v1/must", "editor"); code != http.StatusOK {
		t.Fatalf("must with editor expected 200, got %d", code)
	}
}

func TestInitRouters_OptionAuthDisabled(t *testing.T) {
	resetRouterState(t)
	stubPermChecker(map[string]map[string]bool{
		"viewer": {"mod:view": true},
		"editor": {"mod:delete": true},
	})
	e := setupTestEngine(false)

	if code := doReq(e, http.MethodGet, "/api/test/v1/unauth", ""); code != http.StatusOK {
		t.Fatalf("unauth expected 200, got %d", code)
	}

	if code := doReq(e, http.MethodPost, "/api/test/v1/opt", ""); code != http.StatusOK {
		t.Fatalf("opt without user expected 200 when optionAuth=false, got %d", code)
	}

	if code := doReq(e, http.MethodDelete, "/api/test/v1/must", ""); code != http.StatusUnauthorized {
		t.Fatalf("must without user expected 401, got %d", code)
	}
	if code := doReq(e, http.MethodDelete, "/api/test/v1/must", "viewer"); code != http.StatusForbidden {
		t.Fatalf("must with viewer expected 403, got %d", code)
	}
	if code := doReq(e, http.MethodDelete, "/api/test/v1/must", "editor"); code != http.StatusOK {
		t.Fatalf("must with editor expected 200, got %d", code)
	}
}

func TestInitRouters_NilPermCheckerFailClosed(t *testing.T) {
	resetRouterState(t)
	SetPermChecker(PermModeAll, nil)
	e := setupTestEngine(true)

	if code := doReq(e, http.MethodDelete, "/api/test/v1/must", "editor"); code != http.StatusForbidden {
		t.Fatalf("expected 403 when permCheckers is empty and perms required, got %d", code)
	}
}

func TestPermChecker_AllAndAnyModes(t *testing.T) {
	t.Run("PermModeAll requires all checkers and short-circuits on false", func(t *testing.T) {
		resetRouterState(t)
		secondCalled := false
		SetPermChecker(PermModeAll,
			func(user *ginparam.UserInfo, perms ...string) bool {
				return user.Role == "editor"
			},
			func(user *ginparam.UserInfo, perms ...string) bool {
				secondCalled = true
				return user.Status == "active"
			},
		)

		gin.SetMode(gin.TestMode)
		e := gin.New()
		e.Use(func(c *gin.Context) {
			ginparam.SetUserInfo(c, &ginparam.UserInfo{
				UserID: "u-1",
				Role:   c.GetHeader("X-Test-Role"),
				Status: c.GetHeader("X-Test-Status"),
			})
			c.Next()
		})
		_ = MustAuthAPI(http.MethodGet, "/api/v1/item", func(c *gin.Context) {
			c.String(http.StatusOK, "ok")
		}, "item:read")
		InitRouters(e, true)

		// First checker fails -> second should not be called, 403 returned
		req := httptest.NewRequest(http.MethodGet, "/api/v1/item", nil)
		req.Header.Set("X-Test-Role", "viewer")
		req.Header.Set("X-Test-Status", "active")
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 when first checker fails, got %d", w.Code)
		}
		if secondCalled {
			t.Fatalf("expected second checker not to be called when first fails in PermModeAll")
		}

		// First passes, second fails -> 403
		req = httptest.NewRequest(http.MethodGet, "/api/v1/item", nil)
		req.Header.Set("X-Test-Role", "editor")
		req.Header.Set("X-Test-Status", "disabled")
		w = httptest.NewRecorder()
		e.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 when second checker fails, got %d", w.Code)
		}

		// Both pass -> 200
		req = httptest.NewRequest(http.MethodGet, "/api/v1/item", nil)
		req.Header.Set("X-Test-Role", "editor")
		req.Header.Set("X-Test-Status", "active")
		w = httptest.NewRecorder()
		e.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 when all checkers pass, got %d", w.Code)
		}
	})

	t.Run("PermModeAny passes if any checker returns true and short-circuits", func(t *testing.T) {
		resetRouterState(t)
		secondCalled := false
		UsePermChecker(
			nil,
			func(user *ginparam.UserInfo, perms ...string) bool {
				return user.Role == "admin"
			},
			func(user *ginparam.UserInfo, perms ...string) bool {
				secondCalled = true
				return user.Extra != nil && user.Extra["vip"] == true
			},
		)
		SetPermMode(PermModeAny)

		gin.SetMode(gin.TestMode)
		e := gin.New()
		e.Use(func(c *gin.Context) {
			extra := map[string]interface{}{}
			if c.GetHeader("X-Test-VIP") == "true" {
				extra["vip"] = true
			}
			ginparam.SetUserInfo(c, &ginparam.UserInfo{
				UserID: "u-2",
				Role:   c.GetHeader("X-Test-Role"),
				Extra:  extra,
			})
			c.Next()
		})
		_ = MustAuthAPI(http.MethodGet, "/api/v1/vip", func(c *gin.Context) {
			c.String(http.StatusOK, "ok")
		}, "vip:read")
		InitRouters(e, true)

		// First checker passes -> short-circuit, 200
		req := httptest.NewRequest(http.MethodGet, "/api/v1/vip", nil)
		req.Header.Set("X-Test-Role", "admin")
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 when first checker passes, got %d", w.Code)
		}
		if secondCalled {
			t.Fatalf("expected second checker not to be called when first passes in PermModeAny")
		}

		// First fails, second passes via Extra -> 200
		req = httptest.NewRequest(http.MethodGet, "/api/v1/vip", nil)
		req.Header.Set("X-Test-Role", "guest")
		req.Header.Set("X-Test-VIP", "true")
		w = httptest.NewRecorder()
		e.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 when second checker passes, got %d", w.Code)
		}

		// Both fail -> 403
		req = httptest.NewRequest(http.MethodGet, "/api/v1/vip", nil)
		req.Header.Set("X-Test-Role", "guest")
		w = httptest.NewRecorder()
		e.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 when all checkers fail, got %d", w.Code)
		}
	})
}

func TestWebserverCustomRouterOverride(t *testing.T) {
	orig := webserver.GetRouter()
	t.Cleanup(func() {
		webserver.SetRouter(nil)
		webserver.SetDefaultRouter(orig)
	})

	webserver.SetDefaultRouter(func(e *gin.Engine) {
		e.GET("/who", func(c *gin.Context) { c.String(http.StatusOK, "default") })
	})
	webserver.SetRouter(func(e *gin.Engine) {
		e.GET("/who", func(c *gin.Context) { c.String(http.StatusOK, "custom") })
	})

	gin.SetMode(gin.TestMode)
	e := gin.New()
	webserver.GetRouter()(e)
	req := httptest.NewRequest(http.MethodGet, "/who", nil)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Body.String() != "custom" {
		t.Fatalf("expected custom router override, got %d %q", w.Code, w.Body.String())
	}
}
