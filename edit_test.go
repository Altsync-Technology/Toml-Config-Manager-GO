package tomlconfig

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/creachadair/tomledit"
)

func TestEdit(t *testing.T) {
	type settings struct {
		Host    string `toml:"host"`
		Port    int    `toml:"port,omitempty"`
		Ignored int    `toml:"-"`
	}
	path := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(path, []byte("host = 'before' # keep\nother = 123\n"), 0600); err != nil {
		t.Fatal(err)
	}
	builder := New[settings]().SetFileName(path).WithoutEnvironment()
	fields := map[string]reflect.Kind{}
	for name, typ := range builder.Fields() {
		fields[name] = typ.Kind()
	}
	if len(fields) != 2 || fields["host"] != reflect.String || fields["port"] != reflect.Int {
		t.Fatal(fields)
	}
	cfg, err := builder.Open()
	if err != nil {
		t.Fatal(err)
	}
	const host = "name\\line\"ok"
	err = cfg.Edit(func(doc *tomledit.Document) (bool, error) {
		if err := SetField(doc, "host", host); err != nil {
			return false, err
		}
		return true, SetField(doc, "port", 2222)
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Value.Host != host || cfg.Value.Port != 2222 {
		t.Fatal(cfg.Value)
	}
	err = cfg.Edit(func(doc *tomledit.Document) (bool, error) { return true, SetField(doc, "port", "invalid") })
	if err == nil {
		t.Fatal("accepted an invalid field type")
	}
	if err := cfg.Reload(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "# keep") || !strings.Contains(string(data), "123") || cfg.Value.Port != 2222 {
		t.Fatal(string(data), err)
	}
}
