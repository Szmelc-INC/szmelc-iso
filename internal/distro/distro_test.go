package distro

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Szmelc-INC/szmelc-iso/internal/spec"
)

func TestRPMKeysAreFilesNotPatterns(t *testing.T) {
	d := t.TempDir()
	for _, n := range []string{"KEY-a", "KEY-b"} {
		os.WriteFile(filepath.Join(d, n), nil, 0o644)
	}
	r := Request{D: Distro{Keys: d + "/KEY-*", Repos: []spec.Repo{{Name: "base", Server: "https://x"}}}}
	got := rpmRepoFile(r)
	if strings.Contains(got, "*") || strings.Count(got, "file://") != 2 {
		t.Error(got)
	}
}

func TestSignaturesAreRequiredByDefault(t *testing.T) {
	x := spec.Repo{Name: "x", Server: "https://x"}
	if got := PacmanRepos([]spec.Repo{x}); !strings.Contains(got, "SigLevel = Required") {
		t.Error(got)
	}
	r := Request{D: Distro{}, Repos: []spec.Repo{x}}
	if got := rpmRepoFile(r); !strings.Contains(got, "gpgcheck=1") {
		t.Error(got)
	}
	a, _ := Get("alpine", nil)
	x.Sig = "never"
	if _, _, err := Bootstrap(Request{ID: "b", D: a, Arch: "x86_64", Repos: []spec.Repo{x}}); err == nil {
		t.Error("one unsigned apk repository would disable every signature check")
	}
}

func TestKernelIsAddedOnlyWhenNoneIsNamed(t *testing.T) {
	a, _ := Get("arch", nil)
	has := func(ps ...string) bool {
		for _, p := range (Request{D: a, Kernel: true, Packages: ps}).packages() {
			if p == "linux" {
				return true
			}
		}
		return false
	}
	if !has("htop", "linux-firmware", "linux-zen-headers") {
		t.Error("firmware and headers are not kernels")
	}
	if has("linux-zen") {
		t.Error("a named kernel replaces the default")
	}
}
