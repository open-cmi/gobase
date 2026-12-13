package ginparam

import (
	"encoding/json"
	"errors"
	"io"

	"github.com/gin-gonic/gin"
)

// Validator 可选：需要字段校验的结构体实现此接口即可
type Validator interface {
	Validate() error
}

const bodyBytesKey = "_ginparam_body_bytes"

// BindJSON 使用标准库 encoding/json 解析请求体，不引入 gin/binding 和 validator/v10
func BindJSON(c *gin.Context, dst any) error {
	if c == nil || c.Request == nil || c.Request.Body == nil {
		return errors.New("empty request body")
	}
	if err := json.NewDecoder(c.Request.Body).Decode(dst); err != nil {
		return err
	}
	if v, ok := dst.(Validator); ok {
		return v.Validate()
	}
	return nil
}

// BindJSONReusable 替代 c.ShouldBindBodyWithJSON，支持多次解析同一个请求体
func BindJSONReusable(c *gin.Context, dst any) error {
	if c == nil || c.Request == nil {
		return errors.New("empty request body")
	}
	var body []byte
	if cached, ok := c.Get(bodyBytesKey); ok {
		body = cached.([]byte)
	} else {
		if c.Request.Body == nil {
			return errors.New("empty request body")
		}
		var err error
		body, err = io.ReadAll(c.Request.Body)
		if err != nil {
			return err
		}
		c.Set(bodyBytesKey, body)
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return err
	}
	if v, ok := dst.(Validator); ok {
		return v.Validate()
	}
	return nil
}
