package tomlconfig

import (
	"bytes"
	"errors"
	"fmt"
	"iter"
	"os"
	"reflect"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/creachadair/atomicfile"
	"github.com/creachadair/tomledit"
	"github.com/creachadair/tomledit/parser"
)

// Fields lists exported top-level TOML keys in declaration order.
func (builder Builder[T]) Fields() iter.Seq2[string, reflect.Type] {
	return func(yield func(string, reflect.Type) bool) {
		t := reflect.TypeFor[T]()
		if t.Kind() != reflect.Struct {
			return
		}
		// Select - apply TOML names without exposing private or ignored fields.
		for i := range t.NumField() {
			f := t.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("toml"), ",")
			if !f.IsExported() || name == "-" {
				continue
			}
			if name == "" {
				name = f.Name
			}
			if !yield(name, f.Type) {
				return
			}
		}
	}
}

// Edit preserves comments and unknown keys. Return false to skip writing.
func (config *Config[T]) Edit(editFn func(*tomledit.Document) (bool, error)) error {
	info, err := os.Lstat(config.path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", config.path)
	}
	data, err := os.ReadFile(config.path)
	if err != nil {
		return err
	}
	doc, err := tomledit.Parse(bytes.NewReader(data))
	if err != nil {
		return err
	}
	changed, err := editFn(doc)
	if err != nil || !changed {
		return err
	}
	var buf bytes.Buffer
	if err := tomledit.Format(&buf, doc); err != nil {
		return err
	}
	var value T
	if config.defaults != nil {
		value = config.defaults()
	}
	if err := toml.Unmarshal(buf.Bytes(), &value); err != nil {
		return err
	}
	next := *config
	if err := next.apply(value); err != nil {
		return err
	}
	if err := atomicfile.WriteData(config.path, buf.Bytes(), info.Mode().Perm()); err != nil {
		return err
	}
	config.Value = next.Value
	return nil
}

// SetField replaces a top-level scalar without changing its comments.
func SetField(doc *tomledit.Document, key string, value any) error {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(map[string]any{"value": value}); err != nil {
		return err
	}
	entry, err := tomledit.Parse(&buf)
	if err != nil {
		return err
	}
	item := entry.First("value")
	if item == nil || !item.IsMapping() {
		return errors.New("expected a scalar value")
	}
	replacement := item.Value
	switch replacement.X.(type) {
	case parser.Array, parser.Inline:
		return errors.New("expected a scalar value")
	}
	current := doc.First(key)
	if current == nil {
		doc.Global.Items = append(doc.Global.Items, &parser.KeyValue{Name: parser.Key{key}, Value: replacement})
		return nil
	}
	if !current.IsMapping() {
		return fmt.Errorf("%s is not a scalar field", key)
	}
	switch current.Value.X.(type) {
	case parser.Array, parser.Inline:
		return fmt.Errorf("%s is not a scalar field", key)
	}
	current.Value.X = replacement.X
	return nil
}
