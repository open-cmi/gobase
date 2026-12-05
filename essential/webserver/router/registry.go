package router

import (
	"net/http"
	"path"

	"github.com/gin-gonic/gin"
	"github.com/open-cmi/gobase/essential/i18n"
	"github.com/open-cmi/gobase/essential/webserver/auth"
	"github.com/open-cmi/gobase/pkg/ginparam"
)

type AuthMode uint8

const (
	AuthNone AuthMode = iota
	AuthOptional
	AuthRequired
)

type PermMode uint8

const (
	PermModeAll PermMode = iota // AND: all registered checkers must return true (default)
	PermModeAny                 // OR: at least one registered checker must return true
)

type PermChecker func(user *ginparam.UserInfo, perms ...string) bool

type API struct {
	Method   string
	Path     string
	AuthMode AuthMode
	Perms    []string
	Callback gin.HandlerFunc
}

var (
	registeredAPIs []API
	authenticators []auth.Authenticator
	permCheckers   []PermChecker
	permMode       = PermModeAll
)

// UseAuthMiddleware appends authenticators to the default router middleware chain.
func UseAuthMiddleware(auths ...auth.Authenticator) {
	for _, a := range auths {
		if a != nil {
			authenticators = append(authenticators, a)
		}
	}
}

// SetAuthMiddleware replaces the authenticators used by the default router.
func SetAuthMiddleware(auths ...auth.Authenticator) {
	authenticators = nil
	UseAuthMiddleware(auths...)
}

// SetPermMode sets how multiple permission checkers are combined (PermModeAll or PermModeAny).
func SetPermMode(mode PermMode) {
	permMode = mode
}

// UsePermChecker appends permission checkers to the default router.
func UsePermChecker(checkers ...PermChecker) {
	for _, fn := range checkers {
		if fn != nil {
			permCheckers = append(permCheckers, fn)
		}
	}
}

// SetPermChecker replaces the permission checkers and combination mode used by InitRouters.
func SetPermChecker(mode PermMode, checkers ...PermChecker) {
	permMode = mode
	permCheckers = nil
	UsePermChecker(checkers...)
}

func registerAPI(mode AuthMode, method, apiPath string, handler gin.HandlerFunc, perms ...string) error {
	registeredAPIs = append(registeredAPIs, API{
		Method:   method,
		Path:     apiPath,
		AuthMode: mode,
		Perms:    perms,
		Callback: handler,
	})
	return nil
}

// UnauthAPI registers a public API without authentication.
func UnauthAPI(method, path string, handler gin.HandlerFunc) error {
	return registerAPI(AuthNone, method, path, handler)
}

// OptionAuthAPI registers an API whose authentication is controlled by optionAuth.
// Supports multiple permission codes (variadic, OR relation).
func OptionAuthAPI(method, path string, handler gin.HandlerFunc, perms ...string) error {
	return registerAPI(AuthOptional, method, path, handler, perms...)
}

// MustAuthAPI registers a must-auth API and enforces permission codes.
// Supports multiple permission codes (variadic, OR relation).
func MustAuthAPI(method, path string, handler gin.HandlerFunc, perms ...string) error {
	return registerAPI(AuthRequired, method, path, handler, perms...)
}

func joinPaths(absolutePath, relativePath string) string {
	if relativePath == "" {
		return absolutePath
	}
	finalPath := path.Join(absolutePath, relativePath)
	if relativePath[len(relativePath)-1] == '/' && finalPath[len(finalPath)-1] != '/' {
		return finalPath + "/"
	}
	return finalPath
}

// RouterGroup is a stateless helper for registering APIs under a common URL prefix.
type RouterGroup struct {
	prefix string
}

// Group returns a RouterGroup that prepends prefix to registered API paths.
func Group(prefix string) *RouterGroup {
	return &RouterGroup{prefix: prefix}
}

// Group creates a nested RouterGroup with the combined URL prefix.
func (g *RouterGroup) Group(prefix string) *RouterGroup {
	return &RouterGroup{prefix: joinPaths(g.prefix, prefix)}
}

// UnauthAPI registers a public API without authentication under the group's prefix.
func (g *RouterGroup) UnauthAPI(method, path string, handler gin.HandlerFunc) error {
	return UnauthAPI(method, joinPaths(g.prefix, path), handler)
}

// OptionAuthAPI registers an optional-auth API under the group's prefix.
func (g *RouterGroup) OptionAuthAPI(method, path string, handler gin.HandlerFunc, perms ...string) error {
	return OptionAuthAPI(method, joinPaths(g.prefix, path), handler, perms...)
}

// MustAuthAPI registers a must-auth API under the group's prefix.
func (g *RouterGroup) MustAuthAPI(method, path string, handler gin.HandlerFunc, perms ...string) error {
	return MustAuthAPI(method, joinPaths(g.prefix, path), handler, perms...)
}

func checkPerms(user *ginparam.UserInfo, perms []string) bool {
	if len(permCheckers) == 0 {
		return len(perms) == 0
	}
	if permMode == PermModeAny {
		for _, fn := range permCheckers {
			if fn(user, perms...) {
				return true
			}
		}
		return false
	}
	for _, fn := range permCheckers {
		if !fn(user, perms...) {
			return false
		}
	}
	return true
}

func wrapAuthAndPerm(handler gin.HandlerFunc, perms []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := ginparam.GetUserInfo(c)
		if user == nil {
			c.String(http.StatusUnauthorized, "authenticate is required")
			return
		}

		if !checkPerms(user, perms) {
			c.String(http.StatusForbidden, i18n.Sprintf("no permission"))
			return
		}
		handler(c)
	}
}
