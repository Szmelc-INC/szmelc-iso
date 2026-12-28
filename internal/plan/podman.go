package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// Containerize wraps a plan so that the same steps run inside a container
// that has every tool installed. It is the fallback for hosts that lack them;
// only podman is needed. mounts are host directories the plan reads or
// writes; they keep their paths.
func Containerize(p *Plan, stage string, mounts []string) (*Plan, error) {
	pkgs := map[string]bool{"util-linux": true, "arch-install-scripts": true, "distribution-gpg-keys": true}
	for _, t := range p.Tools {
		if t.Name == "makepkg" {
			return nil, fmt.Errorf("local packages cannot be built in the container: makepkg refuses to run as root")
		}
		pkgs[strings.Fields(t.Pkg)[0]] = true
	}
	if pkgs["debootstrap"] {
		pkgs["debian-archive-keyring"], pkgs["ubuntu-keyring"] = true, true
	}
	var list []string
	for k := range pkgs {
		list = append(list, k)
	}
	sort.Strings(list)
	sum := sha256.Sum256([]byte(strings.Join(list, " ")))
	image := "localhost/szmelc-iso-tools:" + hex.EncodeToString(sum[:6])

	script := stage + "/plan.sh"
	vols := ""
	for _, m := range mounts {
		vols += " -v " + Quote(m+":"+m)
	}
	// The outer plan empties the work directory; the inner one must not, as
	// its own script lives there.
	inner := *p
	inner.Steps = nil
	var prepare []Step
	for _, s := range p.Steps {
		if s.ID == "prepare" {
			prepare = append(prepare, s)
			continue
		}
		inner.Steps = append(inner.Steps, s)
	}
	out := &Plan{Title: p.Title + ", in podman", Distro: p.Distro, Arch: p.Arch, Env: p.Env, Artifacts: p.Artifacts, Notes: p.Notes, Lock: p.Lock,
		Tools: []Tool{{Name: "podman", Pkg: "podman"}, {Name: "unshare", Pkg: "util-linux"}}}
	out.Add(prepare...)
	out.Add(
		Step{ID: "toolbox", Title: "Prepare the tool container", Where: Host, Script: fmt.Sprintf(`podman image exists %[1]s && exit 0
podman build -t %[1]s - <<'DOCKERFILE'
FROM docker.io/library/archlinux:latest
RUN pacman -Syu --noconfirm --needed %[2]s && pacman -Scc --noconfirm
DOCKERFILE
`, Quote(image), strings.Join(list, " "))},
		Step{ID: "container", Title: fmt.Sprintf("Run %d build steps in the container", len(inner.Steps)), Where: Host,
			Files:  []File{{Path: script, Mode: 0o755, Data: inner.Script()}},
			Script: fmt.Sprintf("podman run --rm --privileged --network host --security-opt label=disable%s %s bash %s\n", vols, Quote(image), Quote(script))})
	return out, out.Check()
}
