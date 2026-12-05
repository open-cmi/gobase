package router

import (
	"github.com/gin-gonic/gin"
	"github.com/open-cmi/gobase/essential/webserver"
	"github.com/open-cmi/gobase/essential/webserver/router/middleware"
)

func initRouter(e *gin.Engine) {
	middleware.DefaultMiddleware(e)
	middleware.AuthenticateMiddleware(e, authenticators...)
	InitRouters(e, gRouterConf.Auth)
}

func init() {
	webserver.SetDefaultRouter(initRouter)
}
