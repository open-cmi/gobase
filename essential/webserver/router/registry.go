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

type PermChecker func(role string, perms ...string) bool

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
	permChecker    PermChecker
)

// UseAuthenticators appends authenticators to the default router middleware chain.
func UseAuthenticators(auths ...auth.Authenticator) {
	for _, a := range auths {
		if a != nil {
			authenticators = append(authenticators, a)
		}
	}
}

// SetAuthenticators replaces the authenticators used by the default router.
func SetAuthenticators(auths ...auth.Authenticator) {
	authenticators = nil
	UseAuthenticators(auths...)
}

// SetPermChecker sets the role permission checker used by InitRouters.
func SetPermChecker(fn PermChecker) {
	permChecker = fn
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

func wrapAuthAndPerm(handler gin.HandlerFunc, perms []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := ginparam.GetUserInfo(c)
		if user == nil {
			c.String(http.StatusUnauthorized, "authenticate is required")
			return
		}

		if permChecker != nil {
			if !permChecker(user.Role, perms...) {
				c.String(http.StatusForbidden, i18n.Sprintf("no permission"))
				return
			}
		} else if len(perms) > 0 {
			c.String(http.StatusForbidden, i18n.Sprintf("no permission"))
			return
		}
		handler(c)
	}
}

// InitRouters mounts all registered APIs onto the gin engine.
func InitRouters(e *gin.Engine, optionAuth bool) {
	for _, r := range registeredAPIs {
		callback := r.Callback
		if r.AuthMode == AuthRequired || (r.AuthMode == AuthOptional && optionAuth) {
			callback = wrapAuthAndPerm(r.Callback, r.Perms)
		}
		e.Handle(r.Method, r.Path, callback)
	}
}
