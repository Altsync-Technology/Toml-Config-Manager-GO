// Package tomlconfig manages a TOML file backed by a typed Go struct.
package tomlconfig

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
)

// Builder selects the file location and how its contents are loaded.
type Builder[T any] struct {
	root           string
	name           string
	useProgramRoot bool
	useEnvironment bool
	defaults       func() T
}

// New starts with config.toml in the working directory.
func New[T any]() *Builder[T] {
	return &Builder[T]{name: "config.toml", useEnvironment: true}
}

// UseProgramRoot resolves a relative config root from the executable directory.
func (builder *Builder[T]) UseProgramRoot() *Builder[T] {
	builder.useProgramRoot = true
	return builder
}

// SetConfigRoot sets the directory containing the configuration file.
func (builder *Builder[T]) SetConfigRoot(root string) *Builder[T] {
	builder.root = root
	return builder
}

// SetFileName accepts a file name or an absolute path.
func (builder *Builder[T]) SetFileName(name string) *Builder[T] {
	builder.name = name
	return builder
}

// SetDefaults supplies a fresh value before each decode.
func (builder *Builder[T]) SetDefaults(defaults func() T) *Builder[T] {
	builder.defaults = defaults
	return builder
}

// WithoutEnvironment disables overrides from process environment variables.
func (builder *Builder[T]) WithoutEnvironment() *Builder[T] {
	builder.useEnvironment = false
	return builder
}

// Build loads the file, creating it with defaults if it does not exist.
func (builder Builder[T]) Build() (*Config[T], error) {
	return builder.load(true)
}

// Open requires an existing file, including on subsequent reloads.
func (builder Builder[T]) Open() (*Config[T], error) {
	return builder.load(false)
}

// Create writes a new file exclusively. Existing files are never overwritten.
func (builder Builder[T]) Create(value T) (*Config[T], error) {
	config, err := builder.newConfig()
	if err != nil {
		return nil, err
	}
	if err := config.create(value); err != nil {
		return nil, err
	}
	if err := config.apply(value); err != nil {
		return nil, err
	}
	return config, nil
}

func (builder Builder[T]) load(allowCreate bool) (*Config[T], error) {
	config, err := builder.newConfig()
	if err != nil {
		return nil, err
	}
	config.allowCreate = allowCreate
	if err := config.Reload(); err != nil {
		return nil, err
	}
	return config, nil
}

func (builder Builder[T]) newConfig() (*Config[T], error) {
	if reflect.TypeFor[T]().Kind() != reflect.Struct {
		return nil, errors.New("tomlconfig: expected a struct type")
	}
	if builder.name == "" {
		return nil, errors.New("tomlconfig: file name is required")
	}
	path := builder.name
	if !filepath.IsAbs(path) {
		root := builder.root
		if builder.useProgramRoot && !filepath.IsAbs(root) {
			executable, err := os.Executable()
			if err != nil {
				return nil, fmt.Errorf("resolve program directory: %w", err)
			}
			root = filepath.Join(filepath.Dir(executable), root)
		}
		path = filepath.Join(root, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve config path: %w", err)
	}
	return &Config[T]{
		path: path, defaults: builder.defaults, useEnvironment: builder.useEnvironment,
	}, nil
}
