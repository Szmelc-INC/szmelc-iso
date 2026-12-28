package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const anchor = `# top comment
[os]
name      = "SzmelcOS"
label     = "SZMELC"          # ISO volume label, <= 11 chars
arch      = "x86_64"
bootmodes = ["bios.syslinux", "uefi.systemd-boot"]

[pacman]
# keep this comment
packages = [
  "base", "linux",
  "git",  # trailing comment inside the array
]

[[files]]
src  = "a"
dst  = "/a"
mode = "0644"

[[files]]
src  = "b"
dst  = "/b"
mode = "0755"

[hooks]
on_build = '''
  echo "x = y"   # an '=' inside a hook body
'''
`

func writeCfg(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "szmelc.toml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func get(t *testing.T, path, key string) any {
	t.Helper()
	v, ok, err := Get(path, key)
	if err != nil || !ok {
		t.Fatalf("get %s: ok=%v err=%v", key, ok, err)
	}
	return v
}

func read(t *testing.T, p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mustEdit(t *testing.T, path, op, key, val string) {
	t.Helper()
	if _, err := Edit(path, op, key, val); err != nil {
		t.Fatalf("%s %s %q: %v", op, key, val, err)
	}
}

func TestSetScalarKeepsComments(t *testing.T) {
	p := writeCfg(t, anchor)
	mustEdit(t, p, "set", "os.label", "NEWLABEL")
	s := read(t, p)
	if get(t, p, "os.label") != "NEWLABEL" {
		t.Fatal("label not set")
	}
	for _, c := range []string{"# top comment", "# ISO volume label, <= 11 chars", "# keep this comment", "# an '=' inside a hook body"} {
		if !strings.Contains(s, c) {
			t.Errorf("comment lost: %q\n%s", c, s)
		}
	}
	if !strings.Contains(s, `label     = "NEWLABEL"          # ISO`) {
		t.Errorf("alignment / trailing comment not preserved:\n%s", s)
	}
}

func TestSetInsertsMissingKeyIntoItsTable(t *testing.T) {
	p := writeCfg(t, anchor)
	mustEdit(t, p, "set", "os.edition", "desk")
	if get(t, p, "os.edition") != "desk" {
		t.Fatal("edition not inserted")
	}
	s := read(t, p)
	if strings.Index(s, "edition") > strings.Index(s, "[pacman]") {
		t.Errorf("edition inserted outside [os]:\n%s", s)
	}
}

func TestSetCreatesMissingTable(t *testing.T) {
	p := writeCfg(t, "[os]\nname = \"X\"\narch = \"x86_64\"\n")
	mustEdit(t, p, "set", "pacman.packages", "base linux")
	if !reflect.DeepEqual(get(t, p, "pacman.packages"), []any{"base", "linux"}) {
		t.Fatal("packages not created")
	}
}

func TestListAddRmAndDedupe(t *testing.T) {
	p := writeCfg(t, anchor)
	mustEdit(t, p, "add", "pacman.packages", "htop, btop")
	if _, err := Edit(p, "add", "pacman.packages", "git"); err == nil {
		t.Error("adding a present package should fail")
	}
	mustEdit(t, p, "rm", "pacman.packages", "linux")
	want := []any{"base", "git", "htop", "btop"}
	if got := get(t, p, "pacman.packages"); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if _, err := Edit(p, "rm", "pacman.packages", "nope"); err == nil {
		t.Error("removing an absent package should fail")
	}
	if !strings.Contains(read(t, p), "# keep this comment") {
		t.Error("comment above the array lost")
	}
}

func TestEnumAndMultiAreChecked(t *testing.T) {
	p := writeCfg(t, anchor)
	before := read(t, p)
	if _, err := Edit(p, "set", "os.arch", "arm"); err == nil {
		t.Error("invalid arch accepted")
	}
	if _, err := Edit(p, "set", "os.bootmodes", "bios.syslinux.mbr"); err == nil || !strings.Contains(err.Error(), "deprecated") {
		t.Errorf("deprecated bootmode should be refused with a hint, got %v", err)
	}
	if _, err := Edit(p, "set", "os.nope", "x"); err == nil {
		t.Error("unknown key accepted")
	}
	if read(t, p) != before {
		t.Error("a refused edit changed the file")
	}
	mustEdit(t, p, "set", "os.bootmodes", "[\"uefi.grub\"]")
	if !reflect.DeepEqual(get(t, p, "os.bootmodes"), []any{"uefi.grub"}) {
		t.Fatal("TOML array literal not accepted")
	}
}

func TestFilesAddUnsetRm(t *testing.T) {
	p := writeCfg(t, anchor)
	mustEdit(t, p, "add", "files", "src=etc/motd mode=0600")
	if get(t, p, "files[2].dst") != "/etc/motd" || get(t, p, "files[2].mode") != "0600" {
		t.Fatalf("new mapping wrong: %s", read(t, p))
	}
	if strings.Index(read(t, p), "etc/motd") > strings.Index(read(t, p), "[hooks]") {
		t.Error("new [[files]] block should sit with the others, before [hooks]")
	}
	mustEdit(t, p, "set", "files[0].mode", "0640")
	if get(t, p, "files[0].mode") != "0640" {
		t.Fatal("files[0].mode not set")
	}
	mustEdit(t, p, "unset", "files[0]", "")
	if get(t, p, "files[0].src") != "b" {
		t.Fatalf("unset files[0] removed the wrong block:\n%s", read(t, p))
	}
	mustEdit(t, p, "rm", "files", "etc/motd")
	cfg, _, _ := Resolve(p)
	if n := len(cfg["files"].([]any)); n != 1 {
		t.Fatalf("want 1 file mapping left, got %d", n)
	}
	if _, err := Edit(p, "add", "files", "src=x dst=relative"); err == nil {
		t.Error("relative dst accepted")
	}
}

func TestHookMultiline(t *testing.T) {
	p := writeCfg(t, anchor)
	body := "echo one\necho \"two = 2\""
	mustEdit(t, p, "set", "hooks.on_build", body)
	if got := get(t, p, "hooks.on_build"); got != body+"\n" {
		t.Fatalf("hook = %q", got)
	}
	mustEdit(t, p, "set", "hooks.on_first_boot", "systemctl enable sshd")
	if get(t, p, "hooks.on_first_boot") != "systemctl enable sshd" {
		t.Fatal("new hook not inserted")
	}
	mustEdit(t, p, "unset", "hooks.on_build", "")
	if _, ok, _ := Get(p, "hooks.on_build"); ok {
		t.Fatal("hook not removed")
	}
}

func TestReposAddRm(t *testing.T) {
	p := writeCfg(t, anchor)
	mustEdit(t, p, "add", "pacman.repos", "mine=https://r.example/$arch")
	mustEdit(t, p, "add", "pacman.repos", "two=https://t.example/$arch")
	if _, err := Edit(p, "add", "pacman.repos", "mine=https://x"); err == nil {
		t.Error("duplicate repo accepted")
	}
	mustEdit(t, p, "rm", "pacman.repos", "mine")
	v := get(t, p, "pacman.repos").([]any)
	if len(v) != 1 || v[0].(map[string]any)["name"] != "two" {
		t.Fatalf("repos = %v", v)
	}
}

func TestConfigDirSetUsesBangAndAddAppendsToLast(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "10-os.toml"), []byte("[os]\nname = \"A\"\narch = \"x86_64\"\n[pacman]\npackages = [\"base\"]\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "20-more.toml"), []byte("[pacman]\npackages = [\"git\"]\n"), 0o644)

	mustEdit(t, dir, "add", "pacman.packages", "vim")
	if !strings.Contains(read(t, filepath.Join(dir, "20-more.toml")), "vim") {
		t.Error("add should go to the last file defining the array")
	}
	mustEdit(t, dir, "set", "pacman.packages", "linux")
	last := read(t, filepath.Join(dir, "20-more.toml"))
	if !strings.Contains(last, `"packages!"`) {
		t.Errorf("set across files must use the replace marker:\n%s", last)
	}
	if !reflect.DeepEqual(get(t, dir, "pacman.packages"), []any{"linux"}) {
		t.Fatalf("merged = %v", get(t, dir, "pacman.packages"))
	}
	mustEdit(t, dir, "set", "os.name", "B")
	if !strings.Contains(read(t, filepath.Join(dir, "10-os.toml")), `"B"`) {
		t.Error("scalar should be edited where it is defined")
	}
}

func TestValueExtentShapes(t *testing.T) {
	cases := map[string]string{
		`"a\"b" # c`:                      `"a\"b"`,
		`'lit' x`:                         `'lit'`,
		"'''\nx\n'''' tail":               "'''\nx\n''''",
		`[ "a", ["b"], { k = "]" } ] # z`: `[ "a", ["b"], { k = "]" } ]`,
		`true # yes`:                      `true`,
		`0o755`:                           `0o755`,
	}
	for in, want := range cases {
		end, err := valueExtent(in, 0)
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if in[:end] != want {
			t.Errorf("%q: got %q want %q", in, in[:end], want)
		}
	}
	if _, err := valueExtent(`"open`, 0); err == nil {
		t.Error("unterminated string not reported")
	}
}

func TestProjectDirMarker(t *testing.T) {
	t.Setenv("SZMELC_PROJECT", "")
	t.Setenv("SZMELC_ROOT", "")
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ProjectMarker), nil, 0o644)
	os.MkdirAll(filepath.Join(dir, "config.d"), 0o755)
	if got := ProjectDir(filepath.Join(dir, "config.d")); got != dir {
		t.Fatalf("ProjectDir(config.d) = %s, want %s", got, dir)
	}
}

func TestNewTableKeepsTheRestOfTheFile(t *testing.T) {
	p := writeCfg(t, "[os]\nname = \"X\"\narch = \"x86_64\"\n\n[pacman]\npackages = [\"base\"]\n")
	mustEdit(t, p, "set", "hooks.on_build", "echo hi")
	if get(t, p, "os.name") != "X" || get(t, p, "hooks.on_build") != "echo hi" {
		t.Fatalf("file damaged:\n%s", read(t, p))
	}
	if !reflect.DeepEqual(get(t, p, "pacman.packages"), []any{"base"}) {
		t.Fatalf("packages lost:\n%s", read(t, p))
	}
}

func TestDropPath(t *testing.T) {
	m := map[string]any{"os": map[string]any{"name": "a", "arch": "b"}, "files": []any{1, 2}}
	dropPath(m, "os.name")
	dropPath(m, "files[1].mode")
	if _, ok := m["files"]; ok {
		t.Error("indexed path should drop the whole array")
	}
	if _, ok := m["os"].(map[string]any)["name"]; ok {
		t.Error("os.name not dropped")
	}
}

// Editing one repository must not lose fields the edit did not mention.
func TestRepoFieldsSurviveEdits(t *testing.T) {
	p := writeCfg(t, `[os]
name = "x"
arch = "x86_64"
[software]
repos = [ { name = "a", server = "https://a", suite = "s", components = ["c", "d"], key = "k.asc", sig = "optional" } ]
`)
	mustEdit(t, p, "add", "software.repos", "b=https://b key=b.asc")
	c, _, err := Load(p)
	if err != nil || len(c.Software.Repos) != 2 {
		t.Fatalf("%v %+v", err, c.Software.Repos)
	}
	a := c.Software.Repos[0]
	if a.Suite != "s" || len(a.Components) != 2 || a.Key != "k.asc" || a.Sig != "optional" {
		t.Errorf("lost fields: %+v", a)
	}
}

func TestLayersAddSetRemove(t *testing.T) {
	p := writeCfg(t, "[os]\nname = \"x\"\narch = \"x86_64\"\n")
	mustEdit(t, p, "add", "layers", "alp distro=alpine mode=strata packages=a+b expose=apk")
	mustEdit(t, p, "add", "layers", "k distro=arch mode=kernel")
	mustEdit(t, p, "set", "layers[0].release", "edge")
	if _, err := Edit(p, "add", "layers", "alp distro=arch"); err == nil {
		t.Error("duplicate layer accepted")
	}
	mustEdit(t, p, "rm", "layers", "k")
	c, _, err := Load(p)
	if err != nil || len(c.Layers) != 1 || c.Layers[0].Release != "edge" || len(c.Layers[0].Packages) != 2 {
		t.Fatalf("%v %+v", err, c.Layers)
	}
}

func TestBoolKey(t *testing.T) {
	p := writeCfg(t, "[os]\nname = \"x\"\n")
	mustEdit(t, p, "set", "live.autologin", "true")
	if c, _, _ := Load(p); !c.Live.Autologin {
		t.Error("not set")
	}
	if _, err := Edit(p, "set", "live.autologin", "maybe"); err == nil {
		t.Error("accepted a non-boolean")
	}
}

// "key!" inside a table that is seen for the first time is still a marker.
func TestReplaceMarkerInANewTable(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "10.toml"), []byte("[os]\nname = \"x\"\narch = \"x86_64\"\n"), 0o644)
	os.WriteFile(filepath.Join(d, "20.toml"), []byte("[pacman]\n\"packages!\" = [\"a\"]\n"), 0o644)
	if v := get(t, d, "pacman.packages"); len(v.([]any)) != 1 {
		t.Errorf("%v", v)
	}
	fs, err := Validate(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fs {
		if f.Level == "red" {
			t.Errorf("unexpected: %s", f.Msg)
		}
	}
}

func TestSplitThenMergeIsLossless(t *testing.T) {
	p := writeCfg(t, `[os]
name = "x"
arch = "x86_64"
[build]
distro = "debian"
[[layers]]
name = "a"
distro = "alpine"
[distros.foo]
bootstrap = "true"
`)
	d := filepath.Join(t.TempDir(), "config.d")
	if _, err := Split(p, d); err != nil {
		t.Fatal(err)
	}
	a, _, _ := Resolve(p)
	b, _, err := Resolve(d)
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatalf("%v\n%v\n%v", err, a, b)
	}
	if _, err := Split(p, d); err == nil {
		t.Error("split into a used config.d/ must refuse")
	}
}

func TestOwnDistroIsAccepted(t *testing.T) {
	p := writeCfg(t, "[os]\nname = \"x\"\narch = \"x86_64\"\n[distros.mine]\nbootstrap = \"true\"\n")
	mustEdit(t, p, "set", "build.distro", "mine")
	if _, err := Edit(p, "set", "build.distro", "theirs"); err == nil {
		t.Error("unknown distro accepted")
	}
}
