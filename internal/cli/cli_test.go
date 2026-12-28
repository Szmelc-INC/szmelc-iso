package cli

import (
	"reflect"
	"testing"

	"github.com/Szmelc-INC/szmelc-iso/internal/settings"
)

func TestSplitArgs(t *testing.T) {
	got := SplitArgs(`build --test  -c "my dir/x.toml" 'a b' ""`)
	want := []string{"build", "--test", "-c", "my dir/x.toml", "a b", ""}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestAliasExpansion(t *testing.T) {
	a := &app{}
	a.init()
	a.set = &settings.Settings{Aliases: map[string]string{
		"bt":    "build --test",
		"build": "should never win",
	}}
	root := a.rootCmd()
	if got := a.expandAlias(root, []string{"-C", "proj", "bt", "--uefi"}); !reflect.DeepEqual(got, []string{"-C", "proj", "build", "--test", "--uefi"}) {
		t.Errorf("alias: %q", got)
	}
	if got := a.expandAlias(root, []string{"build"}); !reflect.DeepEqual(got, []string{"build"}) {
		t.Errorf("built-in shadowed by alias: %q", got)
	}
}

func TestEditorLineArgs(t *testing.T) {
	if got := EditorLineArgs("/usr/bin/nvim", "f", 3); !reflect.DeepEqual(got, []string{"+3", "f"}) {
		t.Error(got)
	}
	if got := EditorLineArgs("hx", "f", 3); !reflect.DeepEqual(got, []string{"f:3"}) {
		t.Error(got)
	}
	if got := EditorLineArgs("code", "f", 3); !reflect.DeepEqual(got, []string{"--goto", "f:3"}) {
		t.Error(got)
	}
	if got := EditorLineArgs("nano", "f", 0); !reflect.DeepEqual(got, []string{"f"}) {
		t.Error(got)
	}
}
