package build

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Szmelc-INC/szmelc-iso/internal/distro"
	"github.com/Szmelc-INC/szmelc-iso/internal/plan"
	"github.com/Szmelc-INC/szmelc-iso/internal/spec"
)

func dirs(t *testing.T) Dirs {
	t.Helper()
	d := t.TempDir()
	return Dirs{Project: d, Work: d + "/work", Out: d + "/out", Cache: d + "/cache"}
}

func conf(distro string) spec.Config {
	c := spec.Config{OS: spec.OS{Name: "Te'st OS", Arch: "x86_64"}, Build: spec.Build{Distro: distro}}
	c.Hooks = map[string]string{"on_first_boot": "echo hi\n", "customize_airootfs": "echo x\n", "on_build": "echo y\n"}
	return c
}

func compile(t *testing.T, c spec.Config, d Dirs) *plan.Plan {
	t.Helper()
	p, err := Compile(c, d)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func stepOf(p *plan.Plan, id string) *plan.Step {
	for i := range p.Steps {
		if p.Steps[i].ID == id {
			return &p.Steps[i]
		}
	}
	return nil
}

// Every step of every distribution and output must be valid shell.
func TestEveryPlanIsValidShell(t *testing.T) {
	for _, d := range distro.All() {
		for _, outs := range [][]string{{"iso"}, {"iso", "disk", "tar", "squashfs", "oci"}} {
			c := conf(d.ID)
			if d.ID == "nixos" && len(outs) > 1 {
				continue
			}
			c.Build.Outputs = outs
			c.Software.Services = []string{"x"}
			c.Live.User = "live"
			p := compile(t, c, dirs(t))
			for _, s := range append([]plan.Step{{ID: "whole", Script: p.Script()}}, p.Steps...) {
				body := s.Script
				if s.ID != "whole" {
					body = s.Body(p.Env)
				}
				cmd := exec.Command("bash", "-n")
				cmd.Stdin = strings.NewReader(body)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Errorf("%s/%s: %s", d.ID, s.ID, out)
				}
			}
		}
	}
}

func TestLiveInitIsValidShell(t *testing.T) {
	cmd := exec.Command("sh", "-n")
	cmd.Stdin = strings.NewReader(liveInit)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s", out)
	}
}

func TestNativeBuilderSelection(t *testing.T) {
	c := conf("arch")
	if !UsesNative(c) {
		t.Error("a plain Arch ISO must go through mkarchiso")
	}
	c.Build.Outputs = []string{"iso", "disk"}
	if UsesNative(c) {
		t.Error("mkarchiso cannot make disks")
	}
	c = conf("arch")
	c.Layers = []spec.Layer{{Name: "a", Distro: "alpine"}}
	if UsesNative(c) {
		t.Error("mkarchiso cannot graft layers")
	}
	if UsesNative(conf("debian")) {
		t.Error("debian has no native builder here")
	}
}

// mkarchiso: install_dir is [a-z0-9]{1,30}.
func TestInstallDir(t *testing.T) {
	for in, want := range map[string]string{"my-long-distro": "mylongdistro", strings.Repeat("a-", 40): strings.Repeat("a", 30), "": "arch"} {
		if got := installDir(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

// mkarchiso sets the machine id to "uninitialized", so ConditionFirstBoot=no
// would keep the hook from ever running.
func TestFirstBootUnitReallyRuns(t *testing.T) {
	if strings.Contains(firstBootUnit, "ConditionFirstBoot") {
		t.Error("the unit must not depend on ConditionFirstBoot")
	}
	p := compile(t, conf("arch"), dirs(t))
	pr := stepOf(p, "profile")
	var unit, script bool
	for _, f := range pr.Files {
		unit = unit || strings.HasSuffix(f.Path, "szmelc-first-boot.service")
		script = script || strings.HasSuffix(f.Path, "first-boot") && f.Mode == 0o755 && strings.Contains(f.Data, "export OS_NAME=")
	}
	if !unit || !script {
		t.Errorf("unit %v script %v", unit, script)
	}
}

func TestProfiledefSurvivesHostileNames(t *testing.T) {
	c := conf("arch")
	c.OS.Name = "x'; touch /tmp/pwned; '"
	c.OS.Label = "$(id)"
	p := compile(t, c, dirs(t))
	for _, f := range stepOf(p, "profile").Files {
		if !strings.HasSuffix(f.Path, "profiledef.sh") {
			continue
		}
		cmd := exec.Command("bash", "-c", `declare -A file_permissions; eval "$1"; printf '%s|%s|%s' "$iso_label" "$iso_publisher" "$install_dir"`, "_", f.Data)
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.HasPrefix(string(out), "$(id)|x'; touch /tmp/pwned; '|") {
			t.Fatalf("%v %s", err, out)
		}
		return
	}
	t.Fatal("no profiledef.sh")
}

func TestOverlayDirectoryKeepsExecutables(t *testing.T) {
	d := dirs(t)
	bin := filepath.Join(d.Project, "overlay", "tree", "usr", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(bin+"/tool", []byte("x"), 0o755)
	c := conf("arch")
	c.Files = []spec.File{{Src: "tree", Dst: "/"}}
	p := compile(t, c, d)
	for _, f := range stepOf(p, "profile").Files {
		if strings.HasSuffix(f.Path, "profiledef.sh") && !strings.Contains(f.Data, "['/usr/bin/tool']='0:0:755'") {
			t.Error("mkarchiso would drop the executable bit of /usr/bin/tool")
		}
	}
	c.Files = []spec.File{{Src: "../../etc/passwd", Dst: "/x"}}
	if _, err := Compile(c, d); err == nil {
		t.Error("src may not leave overlay/")
	}
}

func TestLayersAreChecked(t *testing.T) {
	bad := []spec.Layer{
		{Name: "Bad Name", Distro: "alpine"}, {Name: "a", Distro: "nope"}, {Name: "a", Distro: "alpine", Mode: "merge"},
		{Name: "a", Distro: "alpine", Mode: "merge", Paths: []string{"../etc"}}, {Name: "a", Distro: "alpine", Expose: []string{"a b"}}, {Name: "a", Distro: "nixos"},
	}
	for _, l := range bad {
		c := conf("debian")
		c.Layers = []spec.Layer{l}
		if _, err := Compile(c, dirs(t)); err == nil {
			t.Errorf("accepted %+v", l)
		}
	}
	c := conf("debian")
	c.Layers = []spec.Layer{{Name: "k", Distro: "arch", Mode: "kernel"}}
	p := compile(t, c, dirs(t))
	if strings.Contains(stepOf(p, "base-install").Script, "linux-image") {
		t.Error("the base must not install its own kernel when a layer provides one")
	}
	if !strings.Contains(stepOf(p, "kernel").Script, "/layers/k") {
		t.Error("the live kernel must come from the layer")
	}
}

func TestSnapshotReset(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(root+"/etc", 0o755)
	os.WriteFile(root+"/etc/os-release", []byte("ID=linuxmint\nID_LIKE=\"ubuntu debian\"\nNAME='Mint'\n"), 0o644)
	p, err := CompileSnapshot(SnapshotOptions{Root: root}, dirs(t))
	if err != nil {
		t.Fatal(err)
	}
	ex := stepOf(p, "copy").Files[0].Data
	for _, want := range []string{"/home/*", "/etc/ssh/ssh_host_*", "/etc/NetworkManager/system-connections/*", "/var/log/**", "/etc/wireguard/*"} {
		if !strings.Contains(ex, want+"\n") {
			t.Errorf("reset mode copies %s", want)
		}
	}
	if stepOf(p, "reset") == nil {
		t.Error("no account reset")
	}
	p, err = CompileSnapshot(SnapshotOptions{Root: root, Mode: SnapshotClone}, dirs(t))
	if err != nil {
		t.Fatal(err)
	}
	if stepOf(p, "reset") != nil || strings.Contains(stepOf(p, "finalize").Script, "root::") {
		t.Error("clone mode must keep accounts and passwords")
	}
	if !strings.Contains(stepOf(p, "handover").Script, "chmod 600") {
		t.Error("a clone holds secrets and must not be world-readable")
	}
	if _, err := CompileSnapshot(SnapshotOptions{Root: root, Exclude: []string{"relative"}}, dirs(t)); err == nil {
		t.Error("unanchored exclude accepted")
	}
}

// The account reset is run for real on fake account files.
func TestResetAccountsScript(t *testing.T) {
	r := t.TempDir()
	os.MkdirAll(r+"/etc/sudoers.d", 0o755)
	w := func(n, s string) { os.WriteFile(r+"/etc/"+n, []byte(s), 0o600) }
	w("passwd", "root:x:0:0::/root:/bin/sh\nann:x:1000:1000::/home/ann:/bin/sh\nnobody:x:65534:65534::/:/bin/false\n")
	w("shadow", "root:$6$a$b:1::::::\nann:$y$x$y:1::::::\ndaemon:*:1::::::\n")
	w("group", "root:x:0:\nwheel:x:10:ann,root\nann:x:1000:\n")
	w("gshadow", "root:::\nwheel:!:ann:ann,root\nann:!::\n")
	w("sudoers.d/a", "ann ALL=(ALL) NOPASSWD: ALL\n")
	w("sudoers.d/w", "%wheel ALL=(ALL) ALL\n")
	out, err := exec.Command("bash", "-euo", "pipefail", "-c", "R="+q(r)+"\n"+resetAccounts).CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	for n, want := range map[string]string{
		"passwd": "root:x:0:0::/root:/bin/sh\nnobody:x:65534:65534::/:/bin/false\n",
		"shadow": "root:!:1::::::\ndaemon:*:1::::::\n",
		"group":  "root:x:0:\nwheel:x:10:root\n", "gshadow": "root:::\nwheel:!::root\n"} {
		if b, _ := os.ReadFile(r + "/etc/" + n); string(b) != want {
			t.Errorf("%s:\n%s", n, b)
		}
	}
	if _, err := os.Stat(r + "/etc/sudoers.d/a"); err == nil {
		t.Error("the user's sudo rule survived")
	}
	if _, err := os.Stat(r + "/etc/sudoers.d/w"); err != nil {
		t.Error("the wheel rule must stay")
	}
}

func TestNixStrings(t *testing.T) {
	if got := nixStr("a\"${x}\\\n"); got != `"a\"\${x}\\\n"` {
		t.Error(got)
	}
	c := conf("nixos")
	c.Software.Packages = []string{"htop; evil"}
	if _, err := Compile(c, dirs(t)); err == nil {
		t.Error("nix injection through a package name")
	}
}

// Preparing a build must never delete files that are not ours.
func TestPrepareRefusesForeignDirectories(t *testing.T) {
	a := append(plan.NamespaceArgv(plan.NS), "true")
	if exec.Command(a[0], a[1:]...).Run() != nil {
		t.Skip("no user namespaces")
	}
	d := dirs(t)
	os.MkdirAll(d.Work, 0o755)
	os.WriteFile(d.Work+"/thesis.txt", []byte("x"), 0o644)
	run := func() error {
		return (&plan.Runner{Out: io.Discard, TmpDir: t.TempDir()}).Run(context.Background(), &plan.Plan{Steps: []plan.Step{prepareStep(d)}})
	}
	if run() == nil {
		t.Error("deleted a directory it does not own")
	}
	if _, err := os.Stat(d.Work + "/thesis.txt"); err != nil {
		t.Fatal("the file is gone")
	}
	os.Remove(d.Work + "/thesis.txt")
	if err := run(); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(d.Work+"/old", nil, 0o644)
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(d.Work + "/old"); err == nil {
		t.Error("its own scratch must be emptied")
	}
}

// Setting any key must change the plan or be refused; silently ignoring it
// would be a lie. Keys that only matter elsewhere are listed with the reason.
func TestNoKeyIsSilentlyIgnored(t *testing.T) {
	t.Setenv("SOURCE_DATE_EPOCH", "1700000000")
	set := map[string]func(c *spec.Config){
		"os.version": func(c *spec.Config) { c.OS.Version = "9.9" }, "os.hostname": func(c *spec.Config) { c.OS.Hostname = "hh" },
		"os.label": func(c *spec.Config) { c.OS.Label = "LL" }, "os.edition": func(c *spec.Config) { c.OS.Edition = "ee" },
		"os.bootmodes": func(c *spec.Config) { c.OS.Bootmodes = []string{"uefi.grub"} }, "build.release": func(c *spec.Config) { c.Build.Release = "rr" },
		"build.mirror": func(c *spec.Config) { c.Build.Mirror = "https://mm" }, "build.compression": func(c *spec.Config) { c.Build.Compression = "lz4" },
		"software.packages": func(c *spec.Config) { c.Software.Packages = []string{"pp"} }, "software.exclude": func(c *spec.Config) { c.Software.Packages, c.Software.Exclude = []string{"aa", "bb"}, []string{"aa"} },
		"software.services": func(c *spec.Config) { c.Software.Services = []string{"ss"} }, "software.flatpaks": func(c *spec.Config) { c.Software.Flatpaks = []string{"ff"} },
		"software.snaps": func(c *spec.Config) { c.Software.Snaps = []string{"sn"} }, "software.repos": func(c *spec.Config) { c.Software.Repos = []spec.Repo{{Name: "re", Server: "https://re"}} },
		"live.user": func(c *spec.Config) { c.Live.User = "uu" }, "live.autologin": func(c *spec.Config) { c.Live.Autologin = true },
		"live.installer": func(c *spec.Config) { c.Live.Installer = true }, "live.cmdline": func(c *spec.Config) { c.Live.Cmdline = []string{"kk"} },
		"nix.modules": func(c *spec.Config) { c.Nix.Modules = []string{"mod.nix"} },
	}
	for _, id := range distro.IDs() {
		d := dirs(t)
		norm := func(c spec.Config) string {
			p, err := Compile(c, d)
			if err != nil {
				return "refused"
			}
			s := p.Script()
			return regexp.MustCompile(`[0-9a-f]{16}`).ReplaceAllString(s, "ID")
		}
		base := norm(conf(id))
		if base == "refused" {
			t.Fatalf("%s does not compile", id)
		}
		for k, f := range set {
			c := conf(id)
			f(&c)
			if norm(c) == base {
				t.Errorf("%s: %s has no effect and no error", id, k)
			}
		}
	}
}
