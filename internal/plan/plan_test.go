package plan

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func needNS(t *testing.T) {
	t.Helper()
	a := append(NamespaceArgv(NS), "true")
	if err := exec.Command(a[0], a[1:]...).Run(); err != nil {
		t.Skip("user namespaces are not available here")
	}
}

func run(t *testing.T, p *Plan) (string, error) {
	t.Helper()
	var out bytes.Buffer
	r := Runner{Out: &out, TmpDir: t.TempDir()}
	err := r.Run(context.Background(), p)
	return out.String(), err
}

func TestQuoteSurvivesTheShell(t *testing.T) {
	nasty := `a'b "c" $HOME $(id) \ ` + "`x`\nnew"
	out, err := exec.Command("bash", "-c", "printf %s "+Quote(nasty)).Output()
	if err != nil || string(out) != nasty {
		t.Fatalf("%v %q", err, out)
	}
}

func TestStepsStopAtTheFirstFailure(t *testing.T) {
	d := t.TempDir()
	p := &Plan{Steps: []Step{
		{ID: "a", Title: "a", Where: Host, Script: "false | true"}, // pipefail
		{ID: "b", Title: "b", Where: Host, Script: "touch " + Quote(d+"/ran")}}}
	_, err := run(t, p)
	var se *StepError
	if !errors.As(err, &se) || se.Step.ID != "a" {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(d + "/ran"); err == nil {
		t.Error("the step after a failure ran")
	}
}

func TestEnvAndFilesReachTheStep(t *testing.T) {
	f := filepath.Join(t.TempDir(), "sub", "f")
	p := &Plan{Env: map[string]string{"X": "it's"}, Steps: []Step{{ID: "a", Where: Host, Env: map[string]string{"Y": "$no"},
		Files: []File{{Path: f, Mode: 0o750, Data: "body"}}, Script: `echo "$X $Y $(cat ` + Quote(f) + `) $(stat -c %a ` + Quote(f) + `)"`}}}
	if out, err := run(t, p); err != nil || out != "it's $no body 750\n" {
		t.Fatalf("%v %q", err, out)
	}
}

func TestNamespaceIsRootAndLeaksNoMounts(t *testing.T) {
	needNS(t)
	d := t.TempDir()
	out, err := run(t, &Plan{Steps: []Step{{ID: "a", Where: NS, Script: "id -u; mount -t tmpfs none " + Quote(d) + "; touch " + Quote(d+"/x")}}})
	if err != nil || strings.TrimSpace(out) != "0" {
		t.Fatalf("%v %q", err, out)
	}
	if es, _ := os.ReadDir(d); len(es) != 0 {
		t.Error("a mount leaked out of the namespace")
	}
}

func TestCancelKillsTheTree(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	t0 := time.Now()
	r := Runner{TmpDir: t.TempDir()}
	err := r.Run(ctx, &Plan{Steps: []Step{{ID: "a", Where: Host, Script: "sleep 60 & wait"}}})
	if err == nil || time.Since(t0) > 8*time.Second {
		t.Fatalf("err %v after %s", err, time.Since(t0))
	}
}

func TestMissingToolsAreNamed(t *testing.T) {
	_, err := run(t, &Plan{Tools: []Tool{{Name: "no-such-tool-x", Pkg: "pkgx"}}, Steps: []Step{{ID: "a", Where: Host}}})
	if !errors.Is(err, ErrMissingTools) || !strings.Contains(err.Error(), "pkgx") {
		t.Fatal(err)
	}
}

func TestScriptIsEquivalent(t *testing.T) {
	needNS(t)
	d := t.TempDir()
	p := &Plan{Title: "t\nx", Env: map[string]string{"V": "a b"}, Tools: []Tool{{Name: "bash", Pkg: "bash"}}, Steps: []Step{
		{ID: "a", Title: "it's a", Where: Host, Files: []File{{Path: d + "/in", Mode: 0o600, Data: "SZMELC_EOF\nx"}}, Script: "cat > " + Quote(d+"/o1") + " < " + Quote(d+"/in") + "\necho \"$V\" >> " + Quote(d+"/o1")},
		{ID: "b", Title: "b", Where: NS, Script: "id -u >> " + Quote(d+"/o1")}}}
	f := filepath.Join(d, "s.sh")
	if err := os.WriteFile(f, []byte(p.Script()), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("bash", f).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(d + "/o1"); string(b) != "SZMELC_EOF\nx\na b\n0\n" {
		t.Fatalf("%q", b)
	}
}

func TestCheck(t *testing.T) {
	if (&Plan{Steps: []Step{{ID: "a"}, {ID: "a"}}}).Check() == nil {
		t.Error("duplicate ids accepted")
	}
	if (&Plan{Steps: []Step{{ID: "a", Where: Chroot, Root: "rel"}}}).Check() == nil {
		t.Error("relative chroot accepted")
	}
}

func TestLockKeepsBuildsApart(t *testing.T) {
	f := filepath.Join(t.TempDir(), "sub", "lock")
	unlock, err := Lock(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, &Plan{Lock: f, Steps: []Step{{ID: "a", Where: Host, Script: "true"}}}); !errors.Is(err, ErrBusy) {
		t.Errorf("err = %v", err)
	}
	unlock()
	if _, err := run(t, &Plan{Lock: f, Steps: []Step{{ID: "a", Where: Host, Script: "true"}}}); err != nil {
		t.Error(err)
	}
}
