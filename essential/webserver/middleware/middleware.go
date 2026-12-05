package middleware

import (
	"github.com/gin-gonic/gin"
)

func DefaultMiddleware(r *gin.Engine) {
	r.Use(LoggerWithConfig(LoggerConfig{}), gin.Recovery())
}
