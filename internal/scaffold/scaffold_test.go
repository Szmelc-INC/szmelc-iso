package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
)

func TestEveryTemplateValidatesClean(t *testing.T) {
	t.Setenv("SZMELC_NO_PKGCHECK", "1")
	t.Setenv("SZMELC_PROJECT", "")
	t.Setenv("SZMELC_ROOT", "")
	for _, tpl := range Templates {
		dir := filepath.Join(t.TempDir(), "p")
		files, err := Create(Options{Dir: dir, Template: tpl.Name, Name: "Test Distro"})
		if err != nil {
			t.Fatalf("%s: %v", tpl.Name, err)
		}
		if len(files) == 0 {
			t.Fatalf("%s: nothing written", tpl.Name)
		}
		fs, err := engine.Validate(filepath.Join(dir, "szmelc.toml"))
		if err != nil {
			t.Fatalf("%s: %v", tpl.Name, err)
		}
		for _, f := range fs {
			t.Errorf("%s: %s %s %s", tpl.Name, f.Level, f.Key, f.Msg)
		}
		if engine.ProjectDir(filepath.Join(dir, "szmelc.toml")) != dir {
			t.Errorf("%s: project marker not honoured", tpl.Name)
		}
	}
}

func TestCreateRefusesNonEmptyAndNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "szmelc.toml"), []byte("# mine\n"), 0o644)
	if _, err := Create(Options{Dir: dir, Name: "X"}); err == nil {
		t.Fatal("non-empty dir accepted without --force")
	}
	if _, err := Create(Options{Dir: dir, Name: "X", Force: true}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "szmelc.toml"))
	if string(b) != "# mine\n" {
		t.Fatal("existing file overwritten")
	}
}

func TestLabelAndSlug(t *testing.T) {
	if l := DefaultLabel("Szmelc Desktop Edition"); len(l) > 11 || !strings.HasPrefix(l, "SZMELC") {
		t.Errorf("label %q", l)
	}
	if s := Slug("  My Distro!! "); s != "my-distro" {
		t.Errorf("slug %q", s)
	}
	if _, err := Create(Options{Dir: t.TempDir(), Name: "X", Label: "WAY_TOO_LONG_LABEL"}); err == nil {
		t.Error("long label accepted")
	}
}
