// szmelc-config — the single source of truth for reading SzmelcISO's TOML config.
//
// Why Go and not pure bash (per DESIGN.md line 13, "state the assumption inline"):
// the anchor config needs array-of-tables, multiline literal strings, deep merge
// and the `key!` replace rule. A correct-enough TOML reader in bash is a tar pit.
// DESIGN.md already mandates Go for the TUI and `go` is present, so a tiny static
// binary that both the CLI (Makefile) and the TUI shell out to adds no new
// dependency and keeps "no logic lives only in the TUI" true.
//
// Everything the bash pipeline needs is exposed as an `emit` sub-output so bash
// never has to parse TOML or JSON itself.
package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

const usage = `szmelc-iso config <command> [args]   (low-level engine)

  resolve <path>              print the merged config as canonical JSON
  merge   <path> [-o FILE]    collapse a config.d/ dir into one TOML document
  split   <file> <outdir>     explode one TOML file into per-section files
  get     <path> <dotted.key> print a single scalar value
  validate <path>             run static checks (red = broken, yellow = suspect)
  outline <path>              JSON rows for the TUI: value, verbose detail,
                              validation level, and the file+line that set each
                              key (so an editor can jump straight to it)
  project <path>              print the project dir (overlay/, pkgbuilds/, work/, out/)
  set     <path> <key> <val>  set a value in place (comments survive)
  unset   <path> <key>        remove a key
  add     <path> <key> <val>  append to an array
  rm      <path> <key> <val>  remove one element from an array
  emit    <path> <what>       derived output for the build pipeline, where <what>:
              profiledef        archiso profiledef.sh
              packages          repo packages, one per line
              local-packages    locally-built packages, one per line
              files             [[files]] entries as  src<TAB>dst<TAB>mode
              repos             [[pacman.repos]] as    name<TAB>server
              bootmodes         space-separated bootmode list
              env               KEY=value lines for hook environment
              hook <name>       resolved hook body (inline text or file contents)

<path> is either a single .toml file or a directory whose *.toml files are
deep-merged in lexical order.

Exit codes: 0 success, 1 runtime/validation failure, 2 usage error.
`

// usageError marks bad invocation (wrong args, unknown target): exit 2, distinct
// from runtime/validation failure (exit 1).
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usageErr(format string, a ...any) error {
	return &usageError{msg: fmt.Sprintf(format, a...)}
}

// Run dispatches one engine sub-command (the old standalone `szmelc-config`
// argv, minus the program name) and returns a process exit code. It is mounted
// under `szmelc-iso config ...`, and the bash pipeline calls it that way.
func Run(args []string) int {
	if len(args) < 1 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	var err error
	switch args[0] {
	case "resolve":
		err = cmdResolve(args[1:])
	case "merge":
		err = cmdMerge(args[1:])
	case "split":
		err = cmdSplit(args[1:])
	case "get":
		err = cmdGet(args[1:])
	case "validate":
		err = cmdValidate(args[1:])
	case "outline":
		err = cmdOutline(args[1:])
	case "emit":
		err = cmdEmit(args[1:])
	case "project":
		err = cmdProject(args[1:])
	case "set", "unset", "add", "rm":
		err = cmdEdit(args[0], args[1:])
	case "-h", "--help", "help":
		fmt.Print(usage)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
	if errors.Is(err, ErrInvalid) {
		return 1 // findings already printed
	}
	if err != nil {
		var ue *usageError
		if errors.As(err, &ue) {
			fmt.Fprintln(os.Stderr, "szmelc-iso config: "+err.Error())
			return 2
		}
		fmt.Fprintln(os.Stderr, "szmelc-iso config: "+err.Error())
		return 1
	}
	return 0
}

// ---------------------------------------------------------------------------
// Loading + merging
// ---------------------------------------------------------------------------

// loadTOMLFiles returns the decoded maps for every file that makes up <path>,
// in the order they must be merged.
func loadTOMLFiles(path string) ([]map[string]any, []string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, nil, err
	}
	var files []string
	if info.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil, nil, err
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".toml") {
				continue
			}
			files = append(files, filepath.Join(path, e.Name()))
		}
		sort.Strings(files) // lexical order, as specified
	} else {
		files = []string{path}
	}
	if len(files) == 0 {
		return nil, nil, fmt.Errorf("no .toml files found under %s", path)
	}
	var maps []map[string]any
	for _, f := range files {
		m := map[string]any{}
		if _, err := tomlDecodeCached(f, &m); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", f, err)
		}
		maps = append(maps, normalizeMap(m))
	}
	return maps, files, nil
}

// fileContents caches each config file's bytes within one run so an input
// that can only be read once (a pipe, e.g. /dev/stdin) survives the several
// decode passes a command makes (validate reads each file for the schema,
// the line map and the merged config).
var fileContents = map[string][]byte{}

// configFileBytes returns a config file's bytes, reading it at most once per
// path per process (pipes like /dev/stdin die on a second read).
func configFileBytes(path string) ([]byte, error) {
	key := filepath.Clean(path)
	if b, ok := fileContents[key]; ok {
		return b, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	fileContents[key] = b
	return b, nil
}

// tomlDecodeCached decodes a config file into v from the cached bytes.
func tomlDecodeCached(path string, v any) (toml.MetaData, error) {
	b, err := configFileBytes(path)
	if err != nil {
		return toml.MetaData{}, err
	}
	return toml.NewDecoder(bytes.NewReader(b)).Decode(v)
}

// resolveConfig loads and merges <path> into one map.
func resolveConfig(path string) (map[string]any, []string, error) {
	maps, files, err := loadTOMLFiles(path)
	if err != nil {
		return nil, nil, err
	}
	acc := map[string]any{}
	for _, m := range maps {
		mergeMap(acc, m)
	}
	return acc, files, nil
}

// normalizeMap rewrites every []map[string]any slice (array-of-tables) into a
// plain []any so the merge logic only has one slice shape to reason about.
func normalizeMap(m map[string]any) map[string]any {
	for k, v := range m {
		m[k] = normalizeValue(v)
	}
	return m
}

func normalizeValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		return normalizeMap(t)
	case []map[string]any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = normalizeMap(e)
		}
		return out
	case []any:
		for i, e := range t {
			t[i] = normalizeValue(e)
		}
		return t
	default:
		return v
	}
}

// mergeMap merges src into dst per DESIGN.md:
//   - scalars: last write wins
//   - tables:  deep-merged
//   - arrays:  appended, UNLESS the key ends in "!" which means replace
//     (and the trailing "!" is stripped from the stored key).
func mergeMap(dst, src map[string]any) {
	for k, v := range src {
		replace := strings.HasSuffix(k, "!")
		key := k
		if replace {
			key = strings.TrimSuffix(k, "!")
		}

		existing, has := dst[key]
		if replace || !has {
			dst[key] = deepCopy(v)
			continue
		}
		switch ev := existing.(type) {
		case map[string]any:
			if sv, ok := v.(map[string]any); ok {
				mergeMap(ev, sv)
				continue
			}
			dst[key] = deepCopy(v) // type changed: last wins
		case []any:
			if sv, ok := v.([]any); ok {
				dst[key] = append(ev, deepCopySlice(sv)...)
				continue
			}
			dst[key] = deepCopy(v)
		default:
			dst[key] = deepCopy(v) // scalar: last wins
		}
	}
}

func deepCopy(v any) any {
	switch t := v.(type) {
	case map[string]any:
		// Merge into an empty table rather than copying key by key, so a
		// "key!" marker is stripped here too (a table seen for the first time).
		out := make(map[string]any, len(t))
		mergeMap(out, t)
		return out
	case []any:
		return deepCopySlice(t)
	default:
		return v
	}
}

func deepCopySlice(s []any) []any {
	out := make([]any, len(s))
	for i, e := range s {
		out[i] = deepCopy(e)
	}
	return out
}

// ---------------------------------------------------------------------------
// Small typed accessors over the merged map
// ---------------------------------------------------------------------------

func getString(m map[string]any, dotted string) (string, bool) {
	v, ok := getPath(m, dotted)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func getPath(m map[string]any, dotted string) (any, bool) {
	parts := strings.Split(dotted, ".")
	var cur any = m
	for _, p := range parts {
		idx := -1
		if i := strings.IndexByte(p, '['); i > 0 && strings.HasSuffix(p, "]") {
			n, err := strconv.Atoi(p[i+1 : len(p)-1])
			if err != nil {
				return nil, false
			}
			p, idx = p[:i], n
		}
		cm, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = cm[p]
		if !ok {
			return nil, false
		}
		if idx >= 0 {
			arr, ok := cur.([]any)
			if !ok || idx >= len(arr) {
				return nil, false
			}
			cur = arr[idx]
		}
	}
	return cur, true
}

func getStringSlice(m map[string]any, dotted string) []string {
	v, ok := getPath(m, dotted)
	if !ok {
		return nil
	}
	raw, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, e := range raw {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func getTableSlice(m map[string]any, dotted string) []map[string]any {
	v, ok := getPath(m, dotted)
	if !ok {
		return nil
	}
	raw, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, e := range raw {
		if t, ok := e.(map[string]any); ok {
			out = append(out, t)
		}
	}
	return out
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	s = strings.ToLower(s)
	s = slugRe.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

// ---------------------------------------------------------------------------
// Commands
// ---------------------------------------------------------------------------

func cmdResolve(args []string) error {
	if len(args) != 1 {
		return usageErr("usage: resolve <path>")
	}
	cfg, _, err := resolveConfig(args[0])
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(cfg)
}

func cmdMerge(args []string) error {
	var out string
	var path string
	for i := 0; i < len(args); i++ {
		if args[i] == "-o" {
			if i+1 >= len(args) || out != "" {
				return usageErr("usage: merge <path> [-o FILE]")
			}
			out = args[i+1]
			i++
			continue
		}
		if path != "" || strings.HasPrefix(args[i], "-") {
			return usageErr("usage: merge <path> [-o FILE]")
		}
		path = args[i]
	}
	if path == "" {
		return usageErr("usage: merge <path> [-o FILE]")
	}
	cfg, _, err := resolveConfig(path)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString("# Generated by `szmelc-iso config merge`. Deep-merged in lexical order.\n\n")
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return err
	}
	if out == "" || out == "-" {
		_, err = os.Stdout.Write(buf.Bytes())
		return err
	}
	return os.WriteFile(out, buf.Bytes(), 0o644)
}

// splitSections is the fixed set of top-level sections we know how to explode.
var splitSections = []string{"os", "build", "pacman", "software", "live", "nix", "layers", "files", "hooks"}

func cmdSplit(args []string) error {
	if len(args) != 2 {
		return usageErr("usage: split <file> <outdir>")
	}
	cfg, _, err := resolveConfig(args[0])
	if err != nil {
		return err
	}
	outdir := args[1]
	if err := os.MkdirAll(outdir, 0o755); err != nil {
		return err
	}
	// Deterministic, lexical-friendly numeric prefixes so a later re-merge
	// reproduces the same order.
	order := map[string]string{"os": "10", "build": "15", "pacman": "20", "software": "25", "live": "30", "nix": "35", "layers": "40", "files": "50", "hooks": "60"}
	wrote := 0
	for _, sec := range splitSections {
		v, ok := cfg[sec]
		if !ok {
			continue
		}
		var buf bytes.Buffer
		fmt.Fprintf(&buf, "# %s — generated by `szmelc-iso config split`\n\n", sec)
		if err := toml.NewEncoder(&buf).Encode(map[string]any{sec: v}); err != nil {
			return err
		}
		name := fmt.Sprintf("%s-%s.toml", order[sec], sec)
		if err := os.WriteFile(filepath.Join(outdir, name), buf.Bytes(), 0o644); err != nil {
			return err
		}
		wrote++
	}
	// Anything we don't have a dedicated bucket for still needs a home.
	rest := map[string]any{}
	for k, v := range cfg {
		if _, known := order[k]; !known {
			rest[k] = v
		}
	}
	if len(rest) > 0 {
		var buf bytes.Buffer
		buf.WriteString("# misc — generated by `szmelc-iso config split`\n\n")
		if err := toml.NewEncoder(&buf).Encode(rest); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(outdir, "90-misc.toml"), buf.Bytes(), 0o644); err != nil {
			return err
		}
		wrote++
	}
	fmt.Fprintf(os.Stderr, "wrote %d files to %s\n", wrote, outdir)
	return nil
}

func cmdGet(args []string) error {
	if len(args) != 2 {
		return usageErr("usage: get <path> <dotted.key>")
	}
	cfg, _, err := resolveConfig(args[0])
	if err != nil {
		return err
	}
	v, ok := getPath(cfg, args[1])
	if !ok {
		return fmt.Errorf("key not found: %s", args[1])
	}
	switch t := v.(type) {
	case string:
		fmt.Println(t)
	case []any:
		for _, e := range t {
			fmt.Println(e)
		}
	default:
		b, _ := json.Marshal(t)
		fmt.Println(string(b))
	}
	return nil
}

func cmdEmit(args []string) error {
	if len(args) < 2 || len(args) > 3 {
		return usageErr("usage: emit <path> <what> [name]")
	}
	if len(args) == 3 && args[1] != "hook" {
		return usageErr("usage: emit <path> %s", args[1])
	}
	cfg, srcFiles, err := resolveConfig(args[0])
	if err != nil {
		return err
	}
	what := args[1]
	switch what {
	case "profiledef":
		return emitProfiledef(cfg, srcFiles)
	case "packages":
		for _, p := range getStringSlice(cfg, "pacman.packages") {
			fmt.Println(p)
		}
	case "local-packages":
		for _, p := range getStringSlice(cfg, "pacman.local_packages") {
			fmt.Println(p)
		}
	case "files":
		for _, f := range getTableSlice(cfg, "files") {
			src, _ := f["src"].(string)
			dst, _ := f["dst"].(string)
			mode, _ := f["mode"].(string)
			fmt.Printf("%s\t%s\t%s\n", src, dst, mode)
		}
	case "repos":
		for _, r := range getTableSlice(cfg, "pacman.repos") {
			name, _ := r["name"].(string)
			server, _ := r["server"].(string)
			fmt.Printf("%s\t%s\n", name, server)
		}
	case "bootmodes":
		fmt.Println(strings.Join(getStringSlice(cfg, "os.bootmodes"), " "))
	case "env":
		emitEnv(cfg)
	case "hook":
		if len(args) != 3 {
			return usageErr("usage: emit <path> hook <name>")
		}
		body, err := resolveHook(cfg, args[2], srcFiles[0])
		if err != nil {
			return err
		}
		fmt.Print(body)
	default:
		return usageErr("unknown emit target %q", what)
	}
	return nil
}

func emitEnv(cfg map[string]any) {
	pairs := [][2]string{
		{"OS_NAME", str(cfg, "os.name")},
		{"OS_LABEL", str(cfg, "os.label")},
		{"OS_EDITION", str(cfg, "os.edition")},
		{"OS_ARCH", firstNonEmpty(str(cfg, "os.arch"), "x86_64")},
	}
	for _, p := range pairs {
		if p[1] == "" {
			continue
		}
		fmt.Printf("%s=%s\n", p[0], shellQuote(p[1]))
	}
}

func str(m map[string]any, k string) string { s, _ := getString(m, k); return s }

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// resolveHook returns the hook body: inline text is returned verbatim; a value
// that names an existing file (resolved relative to the config dir) returns that
// file's contents. An unset hook returns "".
func resolveHook(cfg map[string]any, name, anchorFile string) (string, error) {
	v, ok := getPath(cfg, "hooks."+name)
	if !ok {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("hooks.%s is not a string", name)
	}
	if looksLikePath(s) {
		if filepath.IsAbs(s) {
			b, err := os.ReadFile(s)
			if err != nil {
				return "", fmt.Errorf("hook %s: %w", name, err)
			}
			return string(b), nil
		}
		// Relative hook paths resolve against the project root (where hooks/
		// lives), falling back to the config directory.
		for _, base := range []string{projectRoot(anchorFile), filepath.Dir(anchorFile)} {
			p := filepath.Join(base, s)
			if b, err := os.ReadFile(p); err == nil {
				return string(b), nil
			}
		}
		return "", fmt.Errorf("hook %s: file not found: %s", name, s)
	}
	return s, nil
}

// looksLikePath is the heuristic that separates "hooks/customize.sh" from an
// inline script. A single-line value with no shell metacharacters that ends in
// .sh is treated as a path.
func looksLikePath(s string) bool {
	t := strings.TrimSpace(s)
	if strings.Contains(t, "\n") {
		return false
	}
	return strings.HasSuffix(t, ".sh") && !strings.ContainsAny(t, " \t|&;$()")
}

// ---------------------------------------------------------------------------
// profiledef.sh
// ---------------------------------------------------------------------------

func emitProfiledef(cfg map[string]any, srcFiles []string) error {
	name := firstNonEmpty(str(cfg, "os.name"), "SzmelcOS")
	label := firstNonEmpty(str(cfg, "os.label"), strings.ToUpper(slug(name)))
	arch := firstNonEmpty(str(cfg, "os.arch"), "x86_64")
	id := slug(name)
	if id == "" {
		id = "szmelc"
	}

	bootmodes := getStringSlice(cfg, "os.bootmodes")
	if len(bootmodes) == 0 {
		bootmodes = []string{"bios.syslinux", "uefi.systemd-boot"}
	}
	bm := make([]string, len(bootmodes))
	for i, b := range bootmodes {
		bm[i] = shellQuote(b)
	}

	var fp bytes.Buffer
	// archiso's own baseline permissions, kept so a stock profile still works.
	fp.WriteString("  [\"/etc/shadow\"]=\"0:0:400\"\n")
	fp.WriteString("  [\"/etc/gshadow\"]=\"0:0:400\"\n")
	fp.WriteString("  [\"/root\"]=\"0:0:750\"\n")
	fp.WriteString("  [\"/root/.automated_script.sh\"]=\"0:0:755\"\n")
	fp.WriteString("  [\"/root/.gnupg\"]=\"0:0:700\"\n")
	// Only claim the first-boot script when the hook that generates it is set —
	// archiso chmods every file_permissions entry and a missing target is fatal.
	if v, ok := getString(cfg, "hooks.on_first_boot"); ok && strings.TrimSpace(v) != "" {
		fp.WriteString("  [\"/etc/systemd/system/szmelc-firstboot.sh\"]=\"0:0:755\"\n")
	}
	for _, f := range getTableSlice(cfg, "files") {
		dst, _ := f["dst"].(string)
		mode, _ := f["mode"].(string)
		if dst == "" || mode == "" {
			continue
		}
		// Values are bash-quoted: mkarchiso sources this file.
		fmt.Fprintf(&fp, "  [%s]=%s\n", shellQuote(dst), shellQuote("0:0:"+strings.TrimLeft(mode, "0")))
	}

	tmpl := `#!/usr/bin/env bash
# shellcheck disable=SC2034
#
# Generated by szmelc-iso from:
%s#
# Regenerate with:  make profile   (do not hand-edit)

iso_name=%s
iso_label=%s
iso_publisher=%s
iso_application=%s
iso_version="$(date --date="@${SOURCE_DATE_EPOCH:-$(date +%%s)}" +%%Y.%%m.%%d)"
install_dir=%s
buildmodes=('iso')
bootmodes=(%s)
arch=%s
pacman_conf="pacman.conf"
airootfs_image_type="squashfs"
airootfs_image_tool_options=('-comp' 'xz' '-Xbcj' 'x86' '-b' '1M' '-Xdict-size' '1M')
bootstrap_tarball_compression=('zstd' '-c' '-T0' '--auto-threads=logical' '--long' '-19')
file_permissions=(
%s)
`
	var srcComment bytes.Buffer
	for _, f := range srcFiles {
		fmt.Fprintf(&srcComment, "#   %s\n", strings.ReplaceAll(f, "\n", " "))
	}

	// mkarchiso requires install_dir to match ^[a-z0-9]+$ (no dashes).
	installDir := strings.ReplaceAll(id, "-", "")
	if installDir == "" {
		installDir = "arch"
	}
	out := fmt.Sprintf(tmpl,
		srcComment.String(),
		shellQuote(id), shellQuote(label),
		shellQuote(name+" <https://szmelc.com>"), shellQuote(name+" live / rescue medium"),
		shellQuote(installDir),
		strings.Join(bm, " "),
		shellQuote(arch),
		fp.String(),
	)
	_, err := os.Stdout.WriteString(out)
	return err
}
