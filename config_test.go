package tomlconfig_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	tomlconfig "github.com/Altsync-Technology/Toml-Config-Manager-GO"
)

type Settings struct {
	General struct {
		Token string `toml:"token"`
		Port  uint16 `toml:"port"`
		Debug bool   `toml:"debug"`
	} `toml:"general"`
}

func defaults() Settings {
	var value Settings
	value.General.Port = 8080
	return value
}

func TestBuildSaveReload(t *testing.T) {
	root := filepath.Join(t.TempDir(), "settings")
	file, err := tomlconfig.New[Settings]().SetConfigRoot(root).
		SetFileName("app.toml").SetDefaults(defaults).WithoutEnvironment().Build()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "app.toml")
	if file.FullPath() != path || file.ConfigRoot() != root || file.ConfigFileName() != "app.toml" {
		t.Fatalf("unexpected file location: %s", file.FullPath())
	}
	if file.Value.General.Port != 8080 {
		t.Fatal("missing initial default")
	}
	file.Value.General.Token = "edited"
	if err := file.Save(); err != nil {
		t.Fatal(err)
	}
	file.Value.General.Token = ""
	if err := file.Reload(); err != nil || file.Value.General.Token != "edited" {
		t.Fatalf("saved value did not survive reload: %v", err)
	}
	if err := os.WriteFile(path, []byte("[general]\ndebug = true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := file.Reload(); err != nil {
		t.Fatal(err)
	}
	if file.Value.General.Token != "" || !file.Value.General.Debug || file.Value.General.Port != 8080 {
		t.Error("reload must start with fresh defaults")
	}
}

func TestEnvironmentOverrides(t *testing.T) {
	t.Setenv("General.Token", "from-env")
	t.Setenv("General.Port", "1234")
	t.Setenv("General.Debug", "true")
	builder := tomlconfig.New[Settings]().SetConfigRoot(t.TempDir()).SetDefaults(defaults)
	file, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	general := file.Value.General
	if general.Port != 1234 || !general.Debug || general.Token != "from-env" {
		t.Fatalf("unexpected overrides: %+v", general)
	}
	original, err := builder.WithoutEnvironment().Open()
	if err != nil || original.Value != defaults() {
		t.Fatalf("environment overrides leaked into the new file: %v", err)
	}
	t.Setenv("General.Port", "invalid-input")
	err = file.Reload()
	if err == nil || strings.Contains(err.Error(), "invalid-input") || file.Value.General != general {
		t.Fatalf("invalid override must fail without exposing the value or changing settings: %v", err)
	}
}

func TestNumericOverrides(t *testing.T) {
	type offset int8
	type Limits struct {
		Offset offset
		Scale  float32
	}
	t.Setenv("Offset", "-010")
	t.Setenv("Scale", "1.25")
	file, err := tomlconfig.New[Limits]().SetConfigRoot(t.TempDir()).Build()
	if err != nil {
		t.Fatal(err)
	}
	if file.Value.Offset != -10 || file.Value.Scale != 1.25 {
		t.Fatalf("unexpected numeric overrides: %+v", file.Value)
	}
	t.Setenv("Offset", "128")
	if err := file.Reload(); err == nil || file.Value.Offset != -10 {
		t.Error("overflow must leave the previous value intact")
	}
}

func TestStrictOpenAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.toml")
	builder := tomlconfig.New[Settings]().SetFileName(path).WithoutEnvironment()
	if _, err := builder.Open(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing file, got %v", err)
	}
	file, err := builder.Create(defaults())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[general]\nport = 3\ndebug = 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := file.Reload(); err == nil || file.Value != defaults() {
		t.Fatalf("bad TOML must not replace the last valid value: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := file.Reload(); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected missing file on reload, got %v", err)
	}
}

func TestDirectoryTag(t *testing.T) {
	type Directories struct {
		Paths struct {
			Cache string `tomlconfig:"dir"`
		}
	}
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache", "files")
	t.Setenv("Paths.Cache", cache)
	if _, err := tomlconfig.New[Directories]().SetConfigRoot(dir).Build(); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(cache); err != nil || !info.IsDir() {
		t.Fatalf("missing cache directory: %v", err)
	}
	type Invalid struct {
		Cache int `tomlconfig:"dir"`
	}
	if _, err := tomlconfig.New[Invalid]().SetConfigRoot(t.TempDir()).Build(); err == nil {
		t.Error("expected an error for a non-string directory")
	}
}

func TestConcurrentCreate(t *testing.T) {
	dir := t.TempDir()
	builder := tomlconfig.New[Settings]().SetConfigRoot(dir).WithoutEnvironment()
	var group sync.WaitGroup
	results := make(chan error, 4)
	for range cap(results) {
		group.Go(func() {
			_, err := builder.Create(defaults())
			results <- err
		})
	}
	group.Wait()
	close(results)
	created := 0
	for err := range results {
		if err == nil {
			created++
		} else if !errors.Is(err, os.ErrExist) {
			t.Fatal(err)
		}
	}
	if created != 1 {
		t.Errorf("%d successful creates, want 1", created)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("expected one config file without temporary files: %v, %v", entries, err)
	}
}

func TestProgramRoot(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	relative, err := filepath.Rel(filepath.Dir(executable), dir)
	if err != nil {
		t.Skipf("test directory is on a different volume: %v", err)
	}
	file, err := tomlconfig.New[Settings]().UseProgramRoot().SetConfigRoot(relative).Build()
	if err != nil {
		t.Fatal(err)
	}
	if file.ConfigRoot() != dir {
		t.Errorf("config root = %s, want %s", file.ConfigRoot(), dir)
	}
}

func TestOverrideCompatibility(t *testing.T) {
	type Settings struct {
		Count   int
		Enabled bool
		Token   string
		Names   []string
	}
	t.Setenv("Count", "0009")
	t.Setenv("Enabled", "1")
	t.Setenv("Token", "")
	t.Setenv("Names", "ignored")
	file, err := tomlconfig.New[Settings]().SetConfigRoot(t.TempDir()).Create(Settings{
		Token: "original", Names: []string{"keep"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if file.Value.Count != 9 || !file.Value.Enabled || file.Value.Token != "" || file.Value.Names[0] != "keep" {
		t.Fatalf("unexpected overrides: %+v", file.Value)
	}
	t.Setenv("Enabled", "yes")
	if err := file.Reload(); err == nil || strings.Contains(err.Error(), "yes") {
		t.Fatalf("expected a redacted boolean error, got %v", err)
	}
	t.Setenv("Enabled", "false")
	t.Setenv("Count", "")
	if err := file.Reload(); err == nil || file.Value.Count != 9 || !file.Value.Enabled {
		t.Fatal("empty integer override must fail without replacing the last valid config")
	}
}
