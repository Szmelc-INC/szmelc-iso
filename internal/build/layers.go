package build

import (
	"fmt"
	"strings"

	"github.com/Szmelc-INC/szmelc-iso/internal/distro"
	"github.com/Szmelc-INC/szmelc-iso/internal/plan"
)

// Hybrids. Every [[layers]] entry is a complete root built by its own
// distribution's package manager, then combined with the base system:
//
//	kernel  the image boots this layer's kernel, modules and firmware
//	merge   the listed paths are copied into the base root; `conflict`
//	        decides what happens to files that already exist
//	strata  the whole system lives in /strata/<name>; `expose`d commands are
//	        callable from the base system and run inside it (own libc, own
//	        package manager, shared /home, /tmp, devices and network)

func (x *ctx) kernelLayer() string {
	for _, l := range x.c.Layers {
		if l.Mode == "kernel" {
			return l.Name
		}
	}
	return ""
}

func (x *ctx) layerRoot(name string) string { return x.dirs.Work + "/layers/" + name }

const strataRun = `#!/bin/sh
# szmelc strata: run a command inside another distribution's root.
# usage: strata NAME COMMAND [ARGS…]
[ $# -ge 2 ] || { echo "usage: strata NAME COMMAND [ARGS...]" >&2; ls /strata >&2; exit 2; }
r=/strata/$1; shift
[ -d "$r" ] || { echo "strata: no such system: $r" >&2; exit 1; }
# Not every system merged /sbin and /bin into /usr.
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
if [ "$(id -u)" != 0 ]; then
  command -v bwrap >/dev/null && exec bwrap --bind "$r" / --dev-bind /dev /dev --proc /proc --ro-bind /sys /sys --bind /run /run --bind /tmp /tmp --bind /home /home --ro-bind /etc/resolv.conf /etc/resolv.conf --ro-bind /etc/passwd /etc/passwd --ro-bind /etc/group /etc/group -- "$@"
  echo "strata: run as root, or install bubblewrap" >&2; exit 1
fi
for m in proc sys dev run tmp home; do
  mkdir -p "$r/$m"; grep -q " $r/$m " /proc/mounts || mount --rbind "/$m" "$r/$m"
done
[ -L "$r/etc/resolv.conf" ] || cat /etc/resolv.conf > "$r/etc/resolv.conf" 2>/dev/null
exec chroot "$r" "$@"
`

func (x *ctx) layers(root string) error {
	seen, kernels := map[string]bool{}, 0
	for i, l := range x.c.Layers {
		if l.Name == "" || Slug(l.Name) != l.Name {
			return fmt.Errorf("layers[%d]: name %q must be lower-case letters, digits and dashes", i, l.Name)
		}
		if seen[l.Name] {
			return fmt.Errorf("layers[%d]: duplicate name %q", i, l.Name)
		}
		seen[l.Name] = true
		if l.Mode == "kernel" {
			if kernels++; kernels > 1 {
				return fmt.Errorf("layers[%d]: only one layer can provide the kernel", i)
			}
		}
		d, err := distro.Get(l.Distro, x.c.Distros)
		if err != nil {
			return fmt.Errorf("layers[%d]: %w", i, err)
		}
		lr := x.layerRoot(l.Name)
		steps, tools, err := distro.Bootstrap(distro.Request{ID: "layer-" + l.Name, D: d, Release: l.Release, Arch: x.arch, Mirror: l.Mirror,
			Packages: l.Packages, Repos: l.Repos, Kernel: l.Mode == "kernel", Root: lr, Stage: x.stage("layer-" + l.Name), Cache: x.dirs.Cache, Project: x.dirs.Project})
		if err != nil {
			return fmt.Errorf("layers[%d]: %w", i, err)
		}
		x.p.Need(tools...)
		x.p.Add(steps...)
		st := plan.Step{ID: "graft-" + l.Name, Where: plan.NS}
		head := fmt.Sprintf("R=%s; L=%s\n", q(root), q(lr))
		switch l.Mode {
		case "kernel":
			st.Title = "Graft the " + d.Name + " kernel"
			x.p.Need(plan.Tool{Name: "depmod", Pkg: "kmod"})
			// Follow the base's /lib -> usr/lib layout instead of replacing it.
			st.Script = head + `src=$L/usr/lib; [ -d "$src/modules" ] || src=$L/lib
dst=$R/usr/lib; [ -L "$R/lib" ] || dst=$R/lib
rm -rf "$dst/modules"; mkdir -p "$dst"
cp -a "$src/modules" "$dst/modules"
[ -d "$src/firmware" ] && mkdir -p "$dst/firmware" && cp -a "$src/firmware/." "$dst/firmware/"
ls "$dst/modules"
`
		case "merge":
			if len(l.Paths) == 0 {
				return fmt.Errorf("layers[%d]: merge needs paths = [\"/usr/bin/…\"]", i)
			}
			st.Title = "Merge files from " + l.Name
			var b strings.Builder
			b.WriteString(head)
			flag := map[string]string{"keep": " --ignore-existing", "replace": "", "fail": ""}[l.Conflict]
			x.p.Need(plan.Tool{Name: "rsync", Pkg: "rsync"})
			for _, p := range l.Paths {
				if !strings.HasPrefix(p, "/") || strings.Contains(p, "..") {
					return fmt.Errorf("layers[%d]: path %q must be absolute, without ..", i, p)
				}
				fmt.Fprintf(&b, "p=%s\n[ -e \"$L$p\" ] || [ -L \"$L$p\" ] || { echo \"layer %s has no $p\" >&2; exit 1; }\n", q(p), l.Name)
				if l.Conflict == "fail" {
					b.WriteString("c=$(cd \"$L\" && find \".$p\" ! -type d | while read -r f; do if [ -e \"$R/$f\" ] || [ -L \"$R/$f\" ]; then echo \"$f\"; fi; done | head -n 20)\n[ -z \"$c\" ] || { printf 'these files exist in both systems (set conflict = \"keep\" or \"replace\"):\\n%s\\n' \"$c\" >&2; exit 1; }\n")
				}
				fmt.Fprintf(&b, "rsync -aHAXR%s \"$L/.$p\" \"$R/\"\n", flag)
			}
			st.Script = b.String()
		case "strata":
			st.Title = "Install " + d.Name + " as /strata/" + l.Name
			f := x.stage("strata")
			st.Files = []plan.File{{Path: f, Mode: 0o755, Data: strataRun}}
			st.Script = head + fmt.Sprintf("mkdir -p \"$R/strata\"\nmv \"$L\" \"$R/strata/%s\"\ninstall -Dm755 %s \"$R/usr/local/bin/strata\"\n", l.Name, q(f))
			for _, e := range l.Expose {
				if strings.ContainsAny(e, "/ \t\n'\"") {
					return fmt.Errorf("layers[%d]: expose %q must be a plain command name", i, e)
				}
				st.Script += fmt.Sprintf("[ -e \"$R/usr/local/bin/%[2]s\" ] && { echo \"expose: /usr/local/bin/%[2]s exists already\" >&2; exit 1; }\nprintf '#!/bin/sh\\nexec /usr/local/bin/strata %[1]s %[2]s \"$@\"\\n' > \"$R/usr/local/bin/%[2]s\"; chmod 755 \"$R/usr/local/bin/%[2]s\"\n", l.Name, e)
			}
		default:
			return fmt.Errorf("layers[%d]: unknown mode %q", i, l.Mode)
		}
		x.p.Add(st)
	}
	return nil
}
