package config

import (
	"reflect"
	"time"
)

// Public is the config in effect for the settings page, keyed like the config
// file. A field tagged secret shows only whether it is set.
func (c Config) Public() map[string]any {
	return public(reflect.ValueOf(c)).(map[string]any)
}

var durationType = reflect.TypeFor[time.Duration]()

func public(v reflect.Value) any {
	switch {
	case v.Type() == durationType:
		return time.Duration(v.Int()).String()
	case v.Kind() == reflect.Struct:
		out := map[string]any{}
		for i := range v.NumField() {
			f := v.Type().Field(i)
			name := f.Tag.Get("koanf")
			if name == "" || !f.IsExported() {
				continue
			}
			if f.Tag.Get("secret") == "true" {
				out[name] = map[string]bool{"set": !v.Field(i).IsZero()}
				continue
			}
			out[name] = public(v.Field(i))
		}
		return out
	case v.Kind() == reflect.Slice:
		out := make([]any, v.Len())
		for i := range v.Len() {
			out[i] = public(v.Index(i))
		}
		return out
	}
	return v.Interface()
}
