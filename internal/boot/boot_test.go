package boot

import (
	"regexp"
	"strings"
	"testing"
)

func TestLoginPrompt(t *testing.T) {
	re := regexp.MustCompile(LoginPrompt)
	for _, ok := range []string{"archiso login: ", "(none) login: ", "x\nnix-test login: ", "[root@archiso ~]# "} {
		if !re.MatchString(ok) {
			t.Errorf("%q is a prompt", ok)
		}
	}
	for _, no := range []string{"pam: login: failed for x"[5:6], "Starting login service", "kernel: root@builder compiled this"} {
		if re.MatchString(no) {
			t.Errorf("%q is not a prompt", no)
		}
	}
}

func TestCommand(t *testing.T) {
	a, err := Command(Options{Image: "/a,b.img", Arch: "x86_64"}, "/log", "")
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Join(a, " ")
	for _, want := range []string{"snapshot=on", "file=/a,,b.img", "-nic none", "-serial file:/log"} {
		if !strings.Contains(s, want) {
			t.Errorf("%s: missing %s", s, want)
		}
	}
	if strings.Contains(s, "-enable-kvm") && !strings.Contains(s, "kernel-irqchip=split") {
		t.Error("UEFI countdowns freeze without the split irqchip")
	}
}

func TestClean(t *testing.T) {
	if got := Clean([]byte("\x1b[1;31ma\x1b[0m\r\n")); got != "a\n" {
		t.Errorf("%q", got)
	}
}
