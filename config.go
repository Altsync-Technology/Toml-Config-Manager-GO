package tomlconfig

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"github.com/BurntSushi/toml"
)

// Config holds the current settings. Use Save to persist changes to Value.
type Config[T any] struct {
	Value          T
	path           string
	defaults       func() T
	allowCreate    bool
	useEnvironment bool
}

// FullPath returns the absolute path selected at construction time.
func (config Config[T]) FullPath() string {
	return config.path
}

// ConfigRoot returns the directory containing the file.
func (config Config[T]) ConfigRoot() string {
	return filepath.Dir(config.path)
}

// ConfigFileName returns the final component of the file path.
func (config Config[T]) ConfigFileName() string {
	return filepath.Base(config.path)
}

// Reload replaces Value only after the entire configuration loads successfully.
func (config *Config[T]) Reload() error {
	var value T
	if config.defaults != nil {
		value = config.defaults()
	}
	_, err := toml.DecodeFile(config.path, &value)
	if config.allowCreate && errors.Is(err, os.ErrNotExist) {
		err = config.create(value)
		if errors.Is(err, os.ErrExist) {
			// A concurrent initializer created the file first.
			_, err = toml.DecodeFile(config.path, &value)
		}
	}
	if err != nil {
		return fmt.Errorf("load config %s: %w", config.path, err)
	}
	return config.apply(value)
}

func (config *Config[T]) apply(value T) error {
	if err := applyFields(reflect.ValueOf(&value).Elem(), "", config.useEnvironment); err != nil {
		return fmt.Errorf("apply config %s: %w", config.path, err)
	}
	config.Value = value
	return nil
}

// Save writes the current Value, including any environment overrides.
func (config Config[T]) Save() error {
	return config.write(config.Value, false)
}

func (config Config[T]) create(value T) error {
	return config.write(value, true)
}

func (config Config[T]) write(value T, exclusive bool) (err error) {
	var content bytes.Buffer
	if err := toml.NewEncoder(&content).Encode(value); err != nil {
		return fmt.Errorf("encode config %s: %w", config.path, err)
	}
	if err := os.MkdirAll(config.ConfigRoot(), 0700); err != nil {
		return err
	}
	// Stage the entire file before publishing it.
	temp, err := os.CreateTemp(config.ConfigRoot(), ".tomlconfig-*")
	if err != nil {
		return err
	}
	defer func() {
		if cleanupErr := os.Remove(temp.Name()); !errors.Is(cleanupErr, os.ErrNotExist) {
			err = errors.Join(err, cleanupErr)
		}
	}()
	_, err = temp.Write(content.Bytes())
	if err := errors.Join(err, temp.Close()); err != nil {
		return fmt.Errorf("write config %s: %w", config.path, err)
	}
	if exclusive {
		if err := os.Link(temp.Name(), config.path); err == nil || errors.Is(err, os.ErrExist) {
			return err
		}
		// FAT and some network shares do not support hard links.
		output, err := os.OpenFile(config.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = output.Write(content.Bytes())
		return errors.Join(err, output.Close())
	}
	return os.Rename(temp.Name(), config.path)
}
