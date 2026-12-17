package diagnose

import (
	"strings"
	"testing"
)

func TestKnownFailures(t *testing.T) {
	cases := map[string]string{
		"error: target not found: htopp":                                                                     "pkg-not-found",
		":: pipewire-jack and jack2 are in conflict. Remove jack2? [y/N]":                                    "pkg-conflict",
		"error: failed to synchronize all databases (unexpected error)":                                      "db-sync",
		"unshare: write failed /proc/self/uid_map: Operation not permitted":                                  "userns",
		"cp: error writing 'x': No space left on device":                                                     "disk-full",
		"!! missing required tool: mkarchiso":                                                                "missing-tool",
		"!! [[files]] src missing: overlay/etc/motd":                                                         "files-src",
		"sudo: a terminal is required to read the password":                                                  "needs-tty",
		"!! did not observe a login prompt within 300s (full log: x)":                                        "boot-timeout",
		"[mkarchiso] WARNING: The 'bios.syslinux.mbr' boot mode is deprecated. Use 'bios.syslinux' instead.": "deprecated-bootmode",
	}
	for line, id := range cases {
		ds := Scan([]string{"noise", line, "more noise"})
		if len(ds) == 0 || ds[0].ID != id {
			t.Errorf("%q: got %+v, want %s", line, ds, id)
			continue
		}
		if ds[0].Doc == "" || len(ds[0].Fixes) == 0 {
			t.Errorf("%s: diagnosis without doc or fixes", id)
		}
	}
	if ds := Scan([]string{"all good"}); len(ds) != 0 {
		t.Errorf("false positive: %+v", ds)
	}
	if g := Generic(2, []string{"a", "last line", ""}); g.Line != "last line" {
		t.Errorf("generic picked %q", g.Line)
	}
}

func TestPackageNameIsCarried(t *testing.T) {
	ds := Scan([]string{"error: target not found: foo-bar"})
	if ds[0].Key != "pacman.packages" || ds[0].Value != "foo-bar" {
		t.Fatalf("%+v", ds[0])
	}
}

func TestSpecificMkarchisoErrorBeatsSummary(t *testing.T) {
	ds := Scan([]string{
		"[mkarchiso] ERROR: Validating 'iso': Invalid install_dir 'e2e-os'. Use only [a-z0-9].",
		"[mkarchiso] INFO: something",
		"[mkarchiso] ERROR: 1 errors were encountered while validating the profile. Aborting.",
	})
	if len(ds) != 1 || !strings.Contains(ds[0].Title, "install_dir") {
		t.Fatalf("%+v", ds)
	}
}

func TestMkinitcpioNoiseIsIgnored(t *testing.T) {
	ds := Scan([]string{"==> ERROR: file not found: /usr/lib/initcpio/ipconfig", "==> ERROR: binary not found: nbd-client"})
	if len(ds) != 0 {
		t.Fatalf("mkinitcpio warnings misread as failures: %+v", ds)
	}
}
