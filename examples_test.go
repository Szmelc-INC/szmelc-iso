package szmelciso

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Szmelc-INC/szmelc-iso/internal/build"
	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
)

// Every shipped example validates without red findings and compiles.
func TestExamplesCompile(t *testing.T) {
	os.Setenv("SZMELC_NO_PKGCHECK", "1")
	fs, _ := filepath.Glob("examples/*/szmelc.toml")
	if len(fs) < 8 {
		t.Fatalf("only %d examples", len(fs))
	}
	for _, f := range fs {
		bad := filepath.Base(filepath.Dir(f)) == "broken-red"
		abs, _ := filepath.Abs(f)
		found, err := engine.Validate(abs)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		reds, _ := engine.Counts(found)
		if bad != (reds > 0) {
			t.Errorf("%s: %d red: %v", f, reds, found)
		}
		if bad {
			continue
		}
		c, _, err := engine.Load(abs)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		if _, err := build.Compile(c, build.DefaultDirs(engine.ProjectDir(abs))); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}
