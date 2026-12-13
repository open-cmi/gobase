package ginparam

import (
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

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

// BindQuery 替代 c.ShouldBindQuery，将 URL Query 参数按 form tag 绑定到结构体，
// 不引入 gin/binding 和 validator/v10，不调用 reflect.Value.Method/MethodByName。
func BindQuery(c *gin.Context, dst any) error {
	if c == nil || c.Request == nil || c.Request.URL == nil {
		return errors.New("empty request")
	}
	if err := bindValues(c.Request.URL.Query(), dst); err != nil {
		return err
	}
	if v, ok := dst.(Validator); ok {
		return v.Validate()
	}
	return nil
}

func bindValues(values url.Values, dst any) error {
	rv := reflect.ValueOf(dst)
	if rv.Kind() != reflect.Ptr || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return errors.New("dst must be a non-nil pointer to struct")
	}
	return bindStruct(values, rv.Elem())
}

func bindStruct(values url.Values, sv reflect.Value) error {
	st := sv.Type()
	for i := 0; i < st.NumField(); i++ {
		sf := st.Field(i)
		fv := sv.Field(i)
		if sf.Anonymous {
			if fv.Kind() == reflect.Struct {
				if err := bindStruct(values, fv); err != nil {
					return err
				}
				continue
			}
			if fv.Kind() == reflect.Ptr && fv.Type().Elem().Kind() == reflect.Struct && fv.CanSet() {
				if fv.IsNil() {
					fv.Set(reflect.New(fv.Type().Elem()))
				}
				if err := bindStruct(values, fv.Elem()); err != nil {
					return err
				}
				continue
			}
		}

		if !sf.IsExported() || !fv.CanSet() {
			continue
		}

		key, defaultVal, hasDefault, skip := parseFormTag(sf)
		if skip {
			continue
		}

		vals, exists := values[key]
		if !exists || len(vals) == 0 {
			if !hasDefault {
				continue
			}
			vals = []string{defaultVal}
		}

		if err := setField(fv, vals, key); err != nil {
			return err
		}
	}
	return nil
}

func parseFormTag(sf reflect.StructField) (key string, defaultVal string, hasDefault bool, skip bool) {
	tag := sf.Tag.Get("form")
	if tag == "-" {
		return "", "", false, true
	}
	if tag == "" {
		return sf.Name, "", false, false
	}
	parts := strings.Split(tag, ",")
	key = parts[0]
	if key == "" {
		key = sf.Name
	}
	for _, opt := range parts[1:] {
		if strings.HasPrefix(opt, "default=") {
			defaultVal = strings.TrimPrefix(opt, "default=")
			hasDefault = true
		}
	}
	return key, defaultVal, hasDefault, false
}

func setField(fv reflect.Value, vals []string, key string) error {
	if fv.Kind() == reflect.Ptr {
		ptr := reflect.New(fv.Type().Elem())
		if err := setField(ptr.Elem(), vals, key); err != nil {
			return err
		}
		fv.Set(ptr)
		return nil
	}

	if fv.Kind() == reflect.Slice {
		slice := reflect.MakeSlice(fv.Type(), len(vals), len(vals))
		for i, raw := range vals {
			if err := setScalar(slice.Index(i), raw, key); err != nil {
				return err
			}
		}
		fv.Set(slice)
		return nil
	}

	return setScalar(fv, vals[0], key)
}

var durationType = reflect.TypeOf(time.Duration(0))

func setScalar(fv reflect.Value, raw string, key string) error {
	if fv.CanAddr() {
		if u, ok := fv.Addr().Interface().(encoding.TextUnmarshaler); ok {
			if err := u.UnmarshalText([]byte(raw)); err != nil {
				return fmt.Errorf("invalid value for %q: %w", key, err)
			}
			return nil
		}
	}

	if fv.Type() == durationType {
		if d, err := time.ParseDuration(raw); err == nil {
			fv.SetInt(int64(d))
			return nil
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid value for %q: %w", key, err)
		}
		fv.SetInt(n)
		return nil
	}

	switch fv.Kind() {
	case reflect.String:
		fv.SetString(raw)
	case reflect.Bool:
		if raw == "" {
			fv.SetBool(false)
			return nil
		}
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return fmt.Errorf("invalid value for %q: %w", key, err)
		}
		fv.SetBool(b)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(raw, 10, fv.Type().Bits())
		if err != nil {
			return fmt.Errorf("invalid value for %q: %w", key, err)
		}
		fv.SetInt(n)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(raw, 10, fv.Type().Bits())
		if err != nil {
			return fmt.Errorf("invalid value for %q: %w", key, err)
		}
		fv.SetUint(n)
	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(raw, fv.Type().Bits())
		if err != nil {
			return fmt.Errorf("invalid value for %q: %w", key, err)
		}
		fv.SetFloat(f)
	default:
		return fmt.Errorf("unsupported field type %s for %q", fv.Type(), key)
	}
	return nil
}
