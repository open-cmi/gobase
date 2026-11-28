package reflectx

import "reflect"

// GetTagValues returns the values of the specified struct tag for all fields of v.
func GetTagValues(v any, tag string) []string {
	values := []string{}
	if v == nil {
		return values
	}

	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return values
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return values
	}

	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		if val, ok := rt.Field(i).Tag.Lookup(tag); ok {
			values = append(values, val)
		}
	}
	return values
}
