package tomlconfig

import (
	"fmt"
	"os"
	"reflect"
	"strconv"
)

func applyFields(value reflect.Value, prefix string, useEnvironment bool) error {
	// Where - ignore private fields and absent optional sections.
	for i := range value.NumField() {
		field := value.Field(i)
		if !field.CanSet() {
			continue
		}
		info := value.Type().Field(i)
		name := prefix + info.Name
		if field.Kind() == reflect.Pointer && !field.IsNil() {
			field = field.Elem()
		}
		isDirectory := info.Tag.Get("tomlconfig") == "dir"
		if isDirectory && field.Kind() != reflect.String {
			return fmt.Errorf("%s must be a string directory path", name)
		}
		if field.Kind() == reflect.Struct {
			if err := applyFields(field, name+".", useEnvironment); err != nil {
				return err
			}
			continue
		}
		if useEnvironment {
			if err := overrideField(field, name); err != nil {
				return err
			}
		}
		if isDirectory {
			if err := createDirectory(name, field.String()); err != nil {
				return err
			}
		}
	}
	return nil
}

func createDirectory(name, path string) error {
	if path == "" {
		return fmt.Errorf("%s must not be an empty directory path", name)
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return fmt.Errorf("create directory for %s: %w", name, err)
	}
	return nil
}

func overrideField(field reflect.Value, name string) error {
	raw, exists := os.LookupEnv(name)
	if !exists {
		return nil
	}
	var value any
	var err error
	typ := field.Type()
	switch {
	case typ.Kind() == reflect.String:
		value = raw
	case typ.Kind() == reflect.Bool:
		value, err = strconv.ParseBool(raw)
	case field.CanInt():
		value, err = strconv.ParseInt(raw, 10, typ.Bits())
	case field.CanUint() && typ.Kind() != reflect.Uintptr:
		value, err = strconv.ParseUint(raw, 10, typ.Bits())
	case field.CanFloat():
		value, err = strconv.ParseFloat(raw, typ.Bits())
	default:
		return nil
	}
	if err != nil {
		// Conversion errors may include a secret environment value.
		return fmt.Errorf("environment variable %s must be a valid %s", name, typ)
	}
	field.Set(reflect.ValueOf(value).Convert(typ))
	return nil
}
