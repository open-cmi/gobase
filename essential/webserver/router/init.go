package router

import (
	"github.com/gin-gonic/gin"
	"github.com/open-cmi/gobase/essential/webserver"
	"github.com/open-cmi/gobase/essential/webserver/router/middleware"
)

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

func initRouter(e *gin.Engine) {
	middleware.DefaultMiddleware(e)
	middleware.AuthenticateMiddleware(e, authenticators...)
	InitRouters(e, gRouterConf.Auth)
}

func init() {
	webserver.SetDefaultRouter(initRouter)
}
