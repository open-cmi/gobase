package ginparam

import "github.com/gin-gonic/gin"

const userInfoKey = "user_info"

// UserInfo represents strongly-typed authenticated user information stored in gin.Context.
type UserInfo struct {
	UserID   string                 `json:"id"`
	Username string                 `json:"username"`
	Email    string                 `json:"email"`
	Role     string                 `json:"role"`
	Status   int                    `json:"status"`
	Extra    map[string]interface{} `json:"extra,omitempty"`
}

// SetUserInfo stores UserInfo in gin.Context.
func SetUserInfo(c *gin.Context, info *UserInfo) {
	if c == nil {
		return
	}
	c.Set(userInfoKey, info)
}

// GetUserInfo retrieves UserInfo from gin.Context, returning nil if absent or invalid.
func GetUserInfo(c *gin.Context) *UserInfo {
	if c == nil {
		return nil
	}
	v, exists := c.Get(userInfoKey)
	if !exists {
		return nil
	}
	switch info := v.(type) {
	case *UserInfo:
		return info
	case UserInfo:
		return &info
	default:
		return nil
	}
}
