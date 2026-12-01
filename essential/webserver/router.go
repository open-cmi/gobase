package webserver

import (
	"github.com/gin-gonic/gin"
)

type RouterFunc func(*gin.Engine)

var routers []RouterFunc

func RegisterRouter(fn RouterFunc) {
	if fn != nil {
		routers = append(routers, fn)
	}
}

func GetRouters() []RouterFunc {
	return routers
}
