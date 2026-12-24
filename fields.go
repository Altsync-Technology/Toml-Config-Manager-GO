package tomlconfig

import (
	"fmt"
	"net/url"
	"os"
	"reflect"
	"strconv"

	"github.com/go-playground/form/v4"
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

var scalarDecoder = form.NewDecoder()

func overrideField(field reflect.Value, name string) error {
	raw, exists := os.LookupEnv(name)
	if !exists {
		return nil
	}
	kind := field.Kind()
	numeric := field.CanInt() || field.CanFloat() || (field.CanUint() && kind != reflect.Uintptr)
	if !numeric && kind != reflect.Bool && kind != reflect.String {
		return nil
	}

	// Form accepts additional boolean spellings and treats native integers as 64-bit.
	var err error
	if kind == reflect.Bool {
		_, err = strconv.ParseBool(raw)
	}
	if strconv.IntSize == 32 && kind == reflect.Int {
		_, err = strconv.Atoi(raw)
	}
	if strconv.IntSize == 32 && kind == reflect.Uint {
		_, err = strconv.ParseUint(raw, 10, 32)
	}
	if err != nil || (numeric && raw == "") ||
		scalarDecoder.Decode(field.Addr().Interface(), url.Values{"": {raw}}) != nil {
		return fmt.Errorf("environment variable %s must be a valid %s", name, field.Type())
	}
	return nil
}
