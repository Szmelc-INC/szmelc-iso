package docs_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/Szmelc-INC/szmelc-iso/docs"
	"github.com/Szmelc-INC/szmelc-iso/internal/distro"
	"github.com/Szmelc-INC/szmelc-iso/internal/engine"
)

func TestReferenceCoversTheProgram(t *testing.T) {
	_, conf, _ := docs.Get("config")
	for _, k := range engine.Keys() {
		if !strings.Contains(conf, "`"+k.Key+"`") {
			t.Errorf("config.md misses %s", k.Key)
		}
	}
	_, ds, _ := docs.Get("distros")
	for _, id := range distro.IDs() {
		if !strings.Contains(ds, "| `"+id+"`") {
			t.Errorf("distros.md misses %s", id)
		}
	}
}

// Every `docs topic` mentioned anywhere must exist.
func TestCrossReferences(t *testing.T) {
	re := regexp.MustCompile("`(?:szmelc-iso )?docs ([a-z-]+)`")
	for _, tp := range docs.Topics() {
		_, body, _ := docs.Get(tp.ID)
		for _, m := range re.FindAllStringSubmatch(body, -1) {
			if _, _, ok := docs.Get(m[1]); !ok {
				t.Errorf("%s.md points at missing page %q", tp.ID, m[1])
			}
		}
	}
}
