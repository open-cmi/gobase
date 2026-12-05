package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/open-cmi/gobase/essential/webserver/auth"
	"github.com/open-cmi/gobase/essential/logger"
	"github.com/open-cmi/gobase/pkg/ginparam"
)

// AuthenticateMiddleware tries each authenticator in order and populates UserInfo on the first match.
func AuthenticateMiddleware(r *gin.Engine, auths ...auth.Authenticator) {
	r.Use(func(c *gin.Context) {
		for _, a := range auths {
			if a == nil {
				continue
			}
			u, err := a.Authenticate(c.Request)
			if err != nil {
				logger.Debugf("authenticate failed: %s\n", err.Error())
				continue
			}
			if u != nil {
				ginparam.SetUserInfo(c, u)
				break
			}
		}
		c.Next()
	})
}
