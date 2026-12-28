// Package engine reads, merges, validates and edits szmelc configs. It is the
// single source of truth for the config format; the CLI, the TUI and the
// builder all go through it.
package engine

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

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

func str(m map[string]any, k string) string { s, _ := getString(m, k); return s }

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// MergeTOML renders the merged config as one TOML document.
func MergeTOML(path string) ([]byte, error) {
	cfg, _, err := resolveConfig(path)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString("# Merged by szmelc-iso.\n\n")
	err = toml.NewEncoder(&buf).Encode(cfg)
	return buf.Bytes(), err
}

// Split explodes a config into one file per section below outdir and returns
// the files written. Merging outdir gives the same config back.
func Split(path, outdir string) ([]string, error) {
	cfg, _, err := resolveConfig(path)
	if err != nil {
		return nil, err
	}
	if m, _ := filepath.Glob(filepath.Join(outdir, "*.toml")); len(m) > 0 {
		return nil, fmt.Errorf("%s already contains .toml files; splitting into it would mix two configs", outdir)
	}
	if err := os.MkdirAll(outdir, 0o755); err != nil {
		return nil, err
	}
	var wrote []string
	n := 10
	write := func(sec string, v any) error {
		var buf bytes.Buffer
		if err := toml.NewEncoder(&buf).Encode(map[string]any{sec: v}); err != nil {
			return err
		}
		f := filepath.Join(outdir, fmt.Sprintf("%d-%s.toml", n, sec))
		n += 5
		wrote = append(wrote, f)
		return os.WriteFile(f, buf.Bytes(), 0o644)
	}
	done := map[string]bool{}
	for _, sec := range append([]string{"os", "build", "pacman", "software", "live", "nix", "layers", "files", "hooks"}, sortedKeys(cfg)...) {
		if v, ok := cfg[sec]; ok && !done[sec] {
			done[sec] = true
			if err := write(sec, v); err != nil {
				return wrote, err
			}
		}
	}
	return wrote, nil
}
