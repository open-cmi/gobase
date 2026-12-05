package webserver

import (
	"github.com/gin-gonic/gin"
)

type RouterFunc func(*gin.Engine)

var (
	defaultRouter RouterFunc
	customRouter  RouterFunc
)

// SetDefaultRouter sets the built-in default router initializer.
func SetDefaultRouter(fn RouterFunc) {
	defaultRouter = fn
}

// SetRouter sets a custom router initializer that overrides the default router.
func SetRouter(fn RouterFunc) {
	customRouter = fn
}

// GetRouter returns the active router initializer, preferring customRouter.
func GetRouter() RouterFunc {
	if customRouter != nil {
		return customRouter
	}
	return defaultRouter
}
