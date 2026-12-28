// Package plan is the contract between "what the config asks for" and "what
// runs". A build is compiled into an ordered list of steps — plain data — so
// the same plan can be executed, shown as a dry run, exported as a standalone
// shell script, serialised to JSON, tested, and drawn as progress in the TUI.
package plan

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Where a step's script runs.
type Where string

const (
	// Host runs as the invoking user.
	Host Where = "host"
	// NS runs as root of a private user+mount+pid namespace (plain mount+pid
	// namespace when already root). Files it creates are owned by the mapped
	// ids, so ownership inside images is right without real root.
	NS Where = "ns"
	// Chroot is NS plus a chroot into Step.Root with /proc, /sys, /dev, /run
	// and DNS prepared. Mounts vanish with the namespace; nothing can leak.
	Chroot Where = "chroot"
)

// File is written before a step's script runs.
type File struct {
	Path string `json:"path"`
	Mode uint32 `json:"mode"`
	Data string `json:"data"`
}

// Step is one unit of work.
type Step struct {
	ID     string            `json:"id"`
	Title  string            `json:"title"`
	Where  Where             `json:"where"`
	Root   string            `json:"root,omitempty"`  // chroot steps: the root directory
	Shell  string            `json:"shell,omitempty"` // chroot steps: interpreter (default /bin/sh)
	Env    map[string]string `json:"env,omitempty"`
	Files  []File            `json:"files,omitempty"` // written on the host first
	Script string            `json:"script"`
}

// Tool is a host program the plan needs.
type Tool struct {
	Name string `json:"name"`
	Pkg  string `json:"pkg"` // Arch package that ships it
	Why  string `json:"why,omitempty"`
	File string `json:"file,omitempty"` // glob that must match, instead of a program
}

// Artifact is a file the plan produces.
type Artifact struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
}

// Plan is a compiled build.
type Plan struct {
	Title     string            `json:"title"`
	Distro    string            `json:"distro"`
	Arch      string            `json:"arch"`
	Env       map[string]string `json:"env,omitempty"`
	Tools     []Tool            `json:"tools"`
	Steps     []Step            `json:"steps"`
	Artifacts []Artifact        `json:"artifacts"`
	Notes     []string          `json:"notes,omitempty"`
	// Lock is a file held for the whole run, so two builds cannot share one
	// scratch directory. Empty: no locking.
	Lock string `json:"lock,omitempty"`
}

// Add appends steps.
func (p *Plan) Add(s ...Step) { p.Steps = append(p.Steps, s...) }

// Need records required host tools once each.
func (p *Plan) Need(ts ...Tool) {
	for _, t := range ts {
		dup := false
		for _, h := range p.Tools {
			dup = dup || h.Name == t.Name
		}
		if !dup {
			p.Tools = append(p.Tools, t)
		}
	}
}

// Missing lists the tools that are not on PATH.
func (p *Plan) Missing() []Tool {
	var out []Tool
	for _, t := range p.Tools {
		if t.File != "" {
			if m, _ := filepath.Glob(t.File); len(m) == 0 {
				out = append(out, t)
			}
		} else if _, err := exec.LookPath(t.Name); err != nil {
			out = append(out, t)
		}
	}
	return out
}

// Check rejects malformed plans early (duplicate ids, chroot without a root).
func (p *Plan) Check() error {
	seen := map[string]bool{}
	for _, s := range p.Steps {
		if s.ID == "" || seen[s.ID] {
			return fmt.Errorf("internal error: empty or duplicate step id %q", s.ID)
		}
		seen[s.ID] = true
		if s.Where == Chroot && !strings.HasPrefix(s.Root, "/") {
			return fmt.Errorf("internal error: chroot step %q has no absolute root", s.ID)
		}
	}
	return nil
}

// Quote single-quotes s for a POSIX shell.
func Quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// QuoteAll quotes and joins words.
func QuoteAll(ws []string) string {
	q := make([]string, len(ws))
	for i, w := range ws {
		q[i] = Quote(w)
	}
	return strings.Join(q, " ")
}

func exports(ms ...map[string]string) string {
	all := map[string]string{}
	for _, m := range ms {
		for k, v := range m {
			all[k] = v
		}
	}
	ks := make([]string, 0, len(all))
	for k := range all {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	var b strings.Builder
	for _, k := range ks {
		fmt.Fprintf(&b, "export %s=%s\n", k, Quote(all[k]))
	}
	return b.String()
}

// nsPrelude defines the helpers NS and chroot steps rely on.
const nsPrelude = `# --- szmelc namespace helpers ---
umask 022
mount --make-rprivate / 2>/dev/null || true
# prepare_root DIR: give DIR a working /dev /proc /sys /run and DNS.
prepare_root() {
  local r=$1 d
  mkdir -p "$r"/{dev,proc,sys,run,tmp}
  mount -t tmpfs -o mode=755 dev "$r/dev"
  for d in null zero full random urandom tty; do
    : > "$r/dev/$d"; mount --bind "/dev/$d" "$r/dev/$d"
  done
  mkdir -p "$r/dev/pts" "$r/dev/shm"
  mount -t devpts -o newinstance,ptmxmode=0666,mode=620 devpts "$r/dev/pts" 2>/dev/null || true
  ln -s pts/ptmx "$r/dev/ptmx"; ln -s /proc/self/fd "$r/dev/fd"
  ln -s /proc/self/fd/0 "$r/dev/stdin"; ln -s /proc/self/fd/1 "$r/dev/stdout"; ln -s /proc/self/fd/2 "$r/dev/stderr"
  mount -t proc proc "$r/proc"
  mount --rbind /sys "$r/sys"
  mount -t tmpfs -o mode=755 run "$r/run"; mkdir -p "$r/run/lock"
  if [ -d "$r/etc" ]; then
    if [ -L "$r/etc/resolv.conf" ]; then
      local t; t=$(readlink "$r/etc/resolv.conf"); case $t in /*) ;; *) t="/etc/$t";; esac
      t=$(realpath -ms "$t")
      case $t in /run/*) mkdir -p "$r${t%/*}"; cat /etc/resolv.conf > "$r$t";; esac
    else
      [ -e "$r/etc/resolv.conf" ] || : > "$r/etc/resolv.conf"
      mount --bind "$(realpath /etc/resolv.conf)" "$r/etc/resolv.conf"
    fi
  fi
}
in_root() {
  local r=$1; shift
  env -i PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin HOME=/root TERM=dumb LANG=C.UTF-8 \
    SYSTEMD_OFFLINE=1 DEBIAN_FRONTEND=noninteractive DEBCONF_NONINTERACTIVE_SEEN=true container=szmelc \
    chroot "$r" "$@"
}
# --- end helpers ---
`

// Body renders the complete bash program a step runs (after namespace entry).
func (s Step) Body(global map[string]string) string {
	var b strings.Builder
	b.WriteString("set -euo pipefail\n")
	b.WriteString(exports(global, s.Env))
	switch s.Where {
	case Host:
		b.WriteString(s.Script)
	case NS:
		b.WriteString(nsPrelude + s.Script)
	case Chroot:
		sh := s.Shell
		if sh == "" {
			sh = "/bin/sh"
		}
		tag := "SZMELC_CHROOT_EOF"
		for strings.Contains(s.Script, tag) {
			tag += "_"
		}
		// The script travels as a file on the root's private /run, so stdin
		// stays free and the interpreter needs no -c quoting.
		fmt.Fprintf(&b, "%sprepare_root %s\ncat > %s/run/szmelc-step <<'%s'\nset -e\n%s%s\n%s\nin_root %s %s /run/szmelc-step\n",
			nsPrelude, Quote(s.Root), Quote(s.Root), tag, exports(global, s.Env), s.Script, tag, Quote(s.Root), Quote(sh))
	}
	b.WriteString("\n")
	return b.String()
}

// Script renders the plan as one standalone bash script.
func (p *Plan) Script() string {
	var b strings.Builder
	fmt.Fprintf(&b, "#!/usr/bin/env bash\n# %s\n# Generated by szmelc-iso. Runs without szmelc-iso installed.\nset -euo pipefail\n", strings.ReplaceAll(p.Title, "\n", " "))
	for _, t := range p.Tools {
		test := "command -v " + Quote(t.Name)
		if t.File != "" {
			test = "compgen -G " + Quote(t.File)
		}
		fmt.Fprintf(&b, "%s >/dev/null || { echo %s >&2; exit 1; }\n", test, Quote("missing tool: "+t.Name+" (package "+t.Pkg+")"))
	}
	b.WriteString("if [ \"$(id -u)\" = 0 ]; then NS=(unshare --mount --pid --fork --kill-child)\n" +
		"else NS=(unshare --map-auto --map-root-user --mount --pid --fork --kill-child); fi\n")
	for i, s := range p.Steps {
		fmt.Fprintf(&b, "\necho %s\n", Quote(fmt.Sprintf(":: [%d/%d] %s", i+1, len(p.Steps), s.Title)))
		for _, f := range s.Files {
			fmt.Fprintf(&b, "mkdir -p \"$(dirname %s)\"\n%s", Quote(f.Path), heredoc("cat > "+Quote(f.Path)+" ", f.Data))
			fmt.Fprintf(&b, "chmod %04o %s\n", f.Mode, Quote(f.Path))
		}
		run := "bash"
		if s.Where != Host {
			run = `"${NS[@]}" bash`
		}
		// The program arrives on fd 3: its children must not find it on stdin.
		b.WriteString(heredoc(run+" /dev/fd/3 </dev/null 3", s.Body(p.Env)))
	}
	return b.String()
}

func heredoc(cmd, data string) string {
	tag := "SZMELC_EOF"
	for strings.Contains(data, tag) {
		tag += "_"
	}
	if data != "" && !strings.HasSuffix(data, "\n") {
		data += "\n"
	}
	return fmt.Sprintf("%s<<'%s'\n%s%s\n", cmd, tag, data, tag)
}
