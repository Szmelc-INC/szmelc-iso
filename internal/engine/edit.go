package engine

// Comment-preserving config edits: `config set|unset|add|rm`.
//
// BurntSushi/toml cannot round-trip a document (re-encoding drops every
// comment), so edits are text patches: a small scanner finds the byte span of
// a key's value, the span is replaced, and the result is re-parsed. If the
// re-parse fails or the merged value is not what was asked for, every touched
// file is restored. The TUI edits exclusively through this API, so anything it
// can change the CLI can change too.
//
// Merge-aware rules for a config.d/ directory:
//   - set on an array rewrites the last file that defines it; if earlier files
//     also define it, the key is renamed to "key!" so the result replaces
//     instead of appending (the documented merge rule).
//   - add appends to the last file that defines the array.
//   - rm / unset touch every file that holds the element / key.
//   - a key that does not exist yet goes into the last file that has its
//     [table], else a new [table] is appended to the last file.

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/sernik77/szmelc-iso/internal/spec"
)

// --- scanner ----------------------------------------------------------------

type kvSpan struct {
	Full      string // dotted, bang-stripped, with global array-of-table index
	Leaf      string // last segment, bang-stripped
	Bang      bool   // raw key ends in "!"
	LineStart int    // start of the line holding the key
	KeyStart  int
	KeyEnd    int
	ValStart  int
	ValEnd    int // exclusive
	LineEnd   int // index just past the '\n' of the line holding ValEnd
}

type tableSpan struct {
	Name      string // "os", "files[1]"
	HdrStart  int
	HdrEnd    int // past the header's '\n'
	LastKVEnd int // LineEnd of the last key in the table, or HdrEnd
	AoT       bool
}

type scanned struct {
	kvs    []kvSpan
	tables []tableSpan
}

// scanText indexes one file. aotBase carries array-of-table counters from the
// files before it (arrays append across files, so indices are global).
func scanText(text string, aotBase map[string]int) (scanned, error) {
	var sc scanned
	section := ""
	tableIdx := -1
	i := 0
	for i < len(text) {
		lineEnd := strings.IndexByte(text[i:], '\n')
		if lineEnd < 0 {
			lineEnd = len(text)
		} else {
			lineEnd += i
		}
		next := lineEnd + 1
		if next > len(text) {
			next = len(text)
		}
		line := text[i:lineEnd]
		t := strings.TrimLeft(line, " \t")
		off := i + len(line) - len(t)
		tt := strings.TrimSpace(t)

		switch {
		case tt == "" || strings.HasPrefix(tt, "#"):
			i = next
			continue
		case strings.HasPrefix(tt, "[["):
			end := strings.Index(tt, "]]")
			if end < 2 {
				return sc, fmt.Errorf("malformed table header: %q", tt)
			}
			name := strings.TrimSpace(tt[2:end])
			id := fmt.Sprintf("%s[%d]", name, aotBase[name])
			aotBase[name]++
			section = id
			sc.tables = append(sc.tables, tableSpan{Name: id, HdrStart: i, HdrEnd: next, LastKVEnd: next, AoT: true})
			tableIdx = len(sc.tables) - 1
			i = next
			continue
		case strings.HasPrefix(tt, "["):
			end := strings.Index(tt, "]")
			if end < 1 {
				return sc, fmt.Errorf("malformed table header: %q", tt)
			}
			section = strings.TrimSpace(tt[1:end])
			sc.tables = append(sc.tables, tableSpan{Name: section, HdrStart: i, HdrEnd: next, LastKVEnd: next})
			tableIdx = len(sc.tables) - 1
			i = next
			continue
		}

		eq := keyEquals(t)
		if eq < 0 {
			i = next
			continue
		}
		rawKey := strings.TrimSpace(t[:eq])
		uq := unquoteKey(rawKey)
		vs := off + eq + 1
		for vs < len(text) && (text[vs] == ' ' || text[vs] == '\t') {
			vs++
		}
		ve, err := valueExtent(text, vs)
		if err != nil {
			return sc, err
		}
		le := strings.IndexByte(text[ve:], '\n')
		if le < 0 {
			le = len(text)
		} else {
			le += ve + 1
		}
		leaf := stripBangs(uq)
		full := leaf
		if section != "" {
			full = section + "." + leaf
		}
		ks := off
		sc.kvs = append(sc.kvs, kvSpan{
			Full: full, Leaf: leaf, Bang: strings.HasSuffix(uq, "!"),
			LineStart: i, KeyStart: ks, KeyEnd: ks + len(rawKey),
			ValStart: vs, ValEnd: ve, LineEnd: le,
		})
		if tableIdx >= 0 {
			sc.tables[tableIdx].LastKVEnd = le
		}
		i = le
	}
	return sc, nil
}

// keyEquals returns the index of the key/value '=' in a line, skipping quoted
// key parts, or -1.
func keyEquals(t string) int {
	var q byte
	for j := 0; j < len(t); j++ {
		c := t[j]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '=':
			return j
		case c == '#':
			return -1
		}
	}
	return -1
}

// valueExtent returns the end (exclusive) of the TOML value starting at i.
func valueExtent(text string, i int) (int, error) {
	if i >= len(text) {
		return i, fmt.Errorf("missing value at end of file")
	}
	rest := text[i:]
	switch {
	case strings.HasPrefix(rest, "'''"):
		j := strings.Index(rest[3:], "'''")
		if j < 0 {
			return 0, fmt.Errorf("unterminated ''' string")
		}
		return extraQuotes(text, i+3+j+3, '\''), nil
	case strings.HasPrefix(rest, `"""`):
		for j := i + 3; j < len(text); j++ {
			if text[j] == '\\' {
				j++
				continue
			}
			if strings.HasPrefix(text[j:], `"""`) {
				return extraQuotes(text, j+3, '"'), nil
			}
		}
		return 0, fmt.Errorf(`unterminated """ string`)
	case rest[0] == '"':
		for j := i + 1; j < len(text); j++ {
			switch text[j] {
			case '\\':
				j++
			case '"':
				return j + 1, nil
			case '\n':
				return 0, fmt.Errorf("unterminated string")
			}
		}
		return 0, fmt.Errorf("unterminated string")
	case rest[0] == '\'':
		j := strings.IndexAny(rest[1:], "'\n")
		if j < 0 || rest[1+j] != '\'' {
			return 0, fmt.Errorf("unterminated literal string")
		}
		return i + 1 + j + 1, nil
	case rest[0] == '[' || rest[0] == '{':
		depth := 0
		for j := i; j < len(text); j++ {
			c := text[j]
			switch c {
			case '"', '\'':
				e, err := valueExtent(text, j)
				if err != nil {
					return 0, err
				}
				j = e - 1
			case '#':
				nl := strings.IndexByte(text[j:], '\n')
				if nl < 0 {
					return 0, fmt.Errorf("unterminated array")
				}
				j += nl
			case '[', '{':
				depth++
			case ']', '}':
				depth--
				if depth == 0 {
					return j + 1, nil
				}
			}
		}
		return 0, fmt.Errorf("unterminated array or inline table")
	default:
		j := i
		for j < len(text) && !strings.ContainsRune(" \t\r\n#,]}", rune(text[j])) {
			j++
		}
		return j, nil
	}
}

func extraQuotes(text string, end int, q byte) int {
	for n := 0; n < 2 && end < len(text) && text[end] == q; n++ {
		end++
	}
	return end
}

// --- rendering --------------------------------------------------------------

// QuoteTOML renders s as a TOML basic string.
func QuoteTOML(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func renderText(s string) string {
	if !strings.Contains(s, "\n") {
		return QuoteTOML(s)
	}
	if strings.Contains(s, "'''") {
		return QuoteTOML(s)
	}
	body := strings.TrimRight(s, "\n")
	return "'''\n" + body + "\n'''"
}

func renderList(items []string, keyLen int) string {
	q := make([]string, len(items))
	for i, it := range items {
		q[i] = QuoteTOML(it)
	}
	compact := "[" + strings.Join(q, ", ") + "]"
	if keyLen+3+len(compact) <= 78 {
		return compact
	}
	var b strings.Builder
	b.WriteString("[\n")
	line := " "
	for _, s := range q {
		if len(line)+len(s)+2 > 76 && strings.TrimSpace(line) != "" {
			b.WriteString(strings.TrimRight(line, " ") + "\n")
			line = " "
		}
		line += " " + s + ","
	}
	if strings.TrimSpace(line) != "" {
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	b.WriteString("]")
	return b.String()
}

// Repo is one repository entry.
type Repo = spec.Repo

// inlineTable renders the set fields of an entry as a TOML inline table.
func inlineTable(fields [][2]string) string {
	var parts []string
	for _, f := range fields {
		if f[1] != "" {
			parts = append(parts, f[0]+" = "+f[1])
		}
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

func quoteSet(s string) string {
	if s == "" {
		return ""
	}
	return QuoteTOML(s)
}

func listSet(xs []string) string {
	if len(xs) == 0 {
		return ""
	}
	q := make([]string, len(xs))
	for i, x := range xs {
		q[i] = QuoteTOML(x)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

func renderRepos(rs []Repo) string {
	if len(rs) == 0 {
		return "[]"
	}
	var b strings.Builder
	b.WriteString("[\n")
	for _, r := range rs {
		b.WriteString("  " + inlineTable([][2]string{{"name", QuoteTOML(r.Name)}, {"server", QuoteTOML(r.Server)}, {"suite", quoteSet(r.Suite)},
			{"components", listSet(r.Components)}, {"key", quoteSet(r.Key)}, {"sig", quoteSet(r.Sig)}}) + ",\n")
	}
	b.WriteString("]")
	return b.String()
}

// --- value parsing ----------------------------------------------------------

// ParseList accepts a TOML array literal, or items separated by commas
// and/or whitespace.
func ParseList(v string) ([]string, error) {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "[") {
		var doc struct{ V []string }
		if _, err := toml.Decode("V = "+v, &doc); err != nil {
			return nil, fmt.Errorf("not a TOML string array: %w", err)
		}
		return doc.V, nil
	}
	f := strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' })
	return f, nil
}

// ParseRepo accepts "name=server" or "name server", optionally followed by
// suite=…, components=a+b, key=… and sig=required|optional|never.
func ParseRepo(v string) (Repo, error) {
	v = strings.TrimSpace(v)
	fields := strings.Fields(v)
	bad := fmt.Errorf("repo must look like name=https://server/$arch [suite=… components=a+b key=… sig=…], got %q", v)
	if len(fields) == 0 {
		return Repo{}, bad
	}
	name, server, ok := strings.Cut(fields[0], "=")
	rest := fields[1:]
	if !ok {
		if len(rest) == 0 {
			return Repo{}, bad
		}
		server, rest = rest[0], rest[1:]
	}
	r := Repo{Name: name, Server: server}
	if name == "" || server == "" {
		return Repo{}, bad
	}
	if !repoNameRe.MatchString(name) {
		return Repo{}, fmt.Errorf("repo name %q may use letters, digits, _ and - only", name)
	}
	for _, f := range rest {
		k, val, ok := strings.Cut(f, "=")
		if !ok || val == "" {
			return Repo{}, bad
		}
		switch k {
		case "suite":
			r.Suite = val
		case "components":
			r.Components = strings.Split(val, "+")
		case "key":
			r.Key = val
		case "sig":
			if !contains(spec.Sigs, val) {
				return Repo{}, fmt.Errorf("sig must be one of %s", strings.Join(spec.Sigs, ", "))
			}
			r.Sig = val
		default:
			return Repo{}, fmt.Errorf("unknown repo field %q (want suite, components, key or sig)", k)
		}
	}
	return r, nil
}

// ParseLayer accepts "name distro=… mode=… [release=…] [packages=a+b]
// [expose=a+b] [paths=/a+/b] [conflict=…] [mirror=…]".
func ParseLayer(v string) (spec.Layer, error) {
	var l spec.Layer
	for i, f := range strings.Fields(v) {
		k, val, ok := strings.Cut(f, "=")
		if !ok {
			if i == 0 {
				l.Name = f
				continue
			}
			return l, fmt.Errorf("layer field %q must look like key=value", f)
		}
		switch k {
		case "name":
			l.Name = val
		case "distro":
			l.Distro = val
		case "release":
			l.Release = val
		case "mirror":
			l.Mirror = val
		case "mode":
			l.Mode = val
		case "conflict":
			l.Conflict = val
		case "packages":
			l.Packages = strings.Split(val, "+")
		case "paths":
			l.Paths = strings.Split(val, "+")
		case "expose":
			l.Expose = strings.Split(val, "+")
		default:
			return l, fmt.Errorf("unknown layer field %q", k)
		}
	}
	if l.Name == "" || l.Distro == "" {
		return l, fmt.Errorf("a layer needs a name and distro=…, e.g. `alpine distro=alpine mode=strata expose=apk`")
	}
	if l.Mode != "" && !contains(spec.LayerModes, l.Mode) {
		return l, fmt.Errorf("mode must be one of %s", strings.Join(spec.LayerModes, ", "))
	}
	if l.Conflict != "" && !contains(spec.ConflictRules, l.Conflict) {
		return l, fmt.Errorf("conflict must be one of %s", strings.Join(spec.ConflictRules, ", "))
	}
	return l, nil
}

func renderLayer(l spec.Layer) string {
	b := "[[layers]]\n"
	for _, f := range [][2]string{{"name", QuoteTOML(l.Name)}, {"distro", QuoteTOML(l.Distro)}, {"release", quoteSet(l.Release)}, {"mirror", quoteSet(l.Mirror)},
		{"mode", quoteSet(l.Mode)}, {"packages", listSet(l.Packages)}, {"paths", listSet(l.Paths)}, {"conflict", quoteSet(l.Conflict)}, {"expose", listSet(l.Expose)}} {
		if f[1] != "" {
			b += f[0] + " = " + f[1] + "\n"
		}
	}
	return b
}

// FileMap is one [[files]] entry.
type FileMap struct{ Src, Dst, Mode string }

// ParseFileMap accepts "src=… dst=… mode=…" (comma or space separated) or
// three positional fields "src dst mode". dst defaults to "/"+src, mode to 0644.
func ParseFileMap(v string) (FileMap, error) {
	var fm FileMap
	fields := strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	var pos []string
	for _, f := range fields {
		k, val, ok := strings.Cut(f, "=")
		if !ok {
			pos = append(pos, f)
			continue
		}
		switch k {
		case "src":
			fm.Src = val
		case "dst":
			fm.Dst = val
		case "mode":
			fm.Mode = val
		default:
			return fm, fmt.Errorf("unknown file field %q (want src, dst, mode)", k)
		}
	}
	for i, p := range pos {
		switch {
		case i == 0 && fm.Src == "":
			fm.Src = p
		case i == 1 && fm.Dst == "":
			fm.Dst = p
		case i == 2 && fm.Mode == "":
			fm.Mode = p
		}
	}
	if fm.Src == "" {
		return fm, fmt.Errorf("a file mapping needs at least src (relative to overlay/)")
	}
	fm.Src = strings.TrimPrefix(fm.Src, "/")
	if fm.Dst == "" {
		fm.Dst = "/" + fm.Src
	}
	if fm.Mode == "" {
		fm.Mode = "0644"
	}
	if !modeRe.MatchString(fm.Mode) {
		return fm, fmt.Errorf("mode %q is not octal (e.g. 0644, 0755)", fm.Mode)
	}
	if !strings.HasPrefix(fm.Dst, "/") {
		return fm, fmt.Errorf("dst %q must be an absolute path on the ISO", fm.Dst)
	}
	return fm, nil
}

// --- the edit transaction ---------------------------------------------------

type doc struct {
	path string
	orig string
	text string
	mode os.FileMode
	sc   scanned
}

type tx struct {
	docs []*doc
}

func openTx(path string) (*tx, error) {
	_, files, err := loadTOMLFiles(path)
	if err != nil {
		return nil, err
	}
	t := &tx{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		fi, _ := os.Stat(f)
		t.docs = append(t.docs, &doc{path: f, orig: string(b), text: string(b), mode: fi.Mode().Perm()})
	}
	return t, t.rescan()
}

func (t *tx) rescan() error {
	aot := map[string]int{}
	for _, d := range t.docs {
		sc, err := scanText(d.text, aot)
		if err != nil {
			return fmt.Errorf("%s: %w", d.path, err)
		}
		d.sc = sc
	}
	return nil
}

// defining returns (doc, span) for every file that sets key, in merge order.
func (t *tx) defining(key string) []struct {
	d  *doc
	kv kvSpan
} {
	var out []struct {
		d  *doc
		kv kvSpan
	}
	for _, d := range t.docs {
		for _, kv := range d.sc.kvs {
			if kv.Full == key {
				out = append(out, struct {
					d  *doc
					kv kvSpan
				}{d, kv})
			}
		}
	}
	return out
}

func (t *tx) table(name string) (*doc, tableSpan, bool) {
	for i := len(t.docs) - 1; i >= 0; i-- {
		d := t.docs[i]
		for j := len(d.sc.tables) - 1; j >= 0; j-- {
			if d.sc.tables[j].Name == name {
				return d, d.sc.tables[j], true
			}
		}
	}
	return nil, tableSpan{}, false
}

func (d *doc) replace(start, end int, s string) {
	d.text = d.text[:start] + s + d.text[end:]
}

// insertKey writes `leaf = value` into [section], creating the table if needed.
func (t *tx) insertKey(section, leaf, value string) {
	line := fmt.Sprintf("%s = %s\n", bareOrQuoted(leaf), value)
	if d, tb, ok := t.table(section); ok {
		d.replace(tb.LastKVEnd, tb.LastKVEnd, ensureNL(d.text[:tb.LastKVEnd])+line)
		return
	}
	d := t.docs[len(t.docs)-1]
	sep := "\n"
	if d.text == "" || strings.HasSuffix(d.text, "\n\n") {
		sep = ""
	}
	d.text = d.text + ensureNL(d.text) + sep + "[" + section + "]\n" + line
}

func ensureNL(s string) string {
	if s == "" || strings.HasSuffix(s, "\n") {
		return ""
	}
	return "\n"
}

var bareKeyRe = func(s string) bool {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return s != ""
}

func bareOrQuoted(k string) string {
	if bareKeyRe(k) {
		return k
	}
	return QuoteTOML(k)
}

func (t *tx) commit() error {
	for _, d := range t.docs {
		if d.text == d.orig {
			continue
		}
		var probe map[string]any
		if _, err := toml.Decode(d.text, &probe); err != nil {
			return fmt.Errorf("edit would produce invalid TOML in %s: %w (nothing written)", d.path, err)
		}
	}
	var written []*doc
	for _, d := range t.docs {
		if d.text == d.orig {
			continue
		}
		if err := atomicWrite(d.path, []byte(d.text), d.mode); err != nil {
			t.rollback(written)
			return err
		}
		written = append(written, d)
	}
	return nil
}

func (t *tx) rollback(ds []*doc) {
	for _, d := range ds {
		_ = atomicWrite(d.path, []byte(d.orig), d.mode)
	}
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".szmelc-edit-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	tmp.Close()
	_ = os.Chmod(tmp.Name(), mode)
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	// Keep the read-once cache honest: after a write, later resolves in this
	// process must see the new bytes (the TUI edits many times in one run).
	fileContents[filepath.Clean(path)] = append([]byte(nil), data...)
	return nil
}

// splitKey: "os.name" -> ("os", "name"); "files[1].mode" -> ("files[1]", "mode").
func splitKey(key string) (string, string) {
	i := strings.LastIndexByte(key, '.')
	if i < 0 {
		return "", key
	}
	return key[:i], key[i+1:]
}

// fileValue decodes the value text of one span.
func fileValue(text string, kv kvSpan) (any, error) {
	var m map[string]any
	if _, err := toml.Decode("V = "+text[kv.ValStart:kv.ValEnd], &m); err != nil {
		return nil, err
	}
	return m["V"], nil
}

func toStrings(v any) []string {
	var out []string
	if a, ok := v.([]any); ok {
		for _, e := range a {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func toRepos(v any) []Repo {
	var maps []map[string]any
	switch a := v.(type) {
	case []map[string]any:
		maps = a
	case []any:
		for _, e := range a {
			if m, ok := e.(map[string]any); ok {
				maps = append(maps, m)
			}
		}
	}
	var out []Repo
	for _, m := range maps {
		f := func(k string) string { s, _ := m[k].(string); return s }
		out = append(out, Repo{Name: f("name"), Server: f("server"), Suite: f("suite"), Components: toStrings(m["components"]), Key: f("key"), Sig: f("sig")})
	}
	return out
}

// Edit applies one operation to the config at path and returns a one-line
// human summary. op is set | unset | add | rm.
func Edit(path, op, key, value string) (string, error) {
	key = strings.TrimSpace(key)
	info, ok := Lookup(key)
	if !ok {
		return "", fmt.Errorf("unknown key %q — list them with `szmelc-iso config keys`", key)
	}
	t, err := openTx(path)
	if err != nil {
		return "", err
	}
	before, _, err := resolveConfig(path)
	if err != nil {
		return "", err
	}
	var summary string
	var want any // expected merged value after a set, for verification
	switch op {
	case "set":
		summary, want, err = t.set(key, info, value)
	case "unset":
		summary, err = t.unset(key)
	case "add":
		summary, err = t.add(key, info, value)
	case "rm":
		summary, err = t.rm(key, info, value)
	default:
		err = fmt.Errorf("unknown edit op %q", op)
	}
	if err != nil {
		return "", err
	}
	if err := t.commit(); err != nil {
		return "", err
	}
	// Verify against the real merge; undo everything on a mismatch.
	cfg, _, rerr := resolveConfig(path)
	if rerr == nil && want != nil {
		if got, _ := getPath(cfg, key); !reflect.DeepEqual(normalizeValue(got), normalizeValue(want)) {
			rerr = fmt.Errorf("after the edit %s resolves to %v, not %v", key, got, want)
		}
	}
	// Everything except the edited key must be exactly as before.
	if rerr == nil {
		b, a := deepCopy(before).(map[string]any), deepCopy(cfg).(map[string]any)
		dropPath(b, key)
		dropPath(a, key)
		pruneEmpty(b)
		pruneEmpty(a)
		if !reflect.DeepEqual(b, a) {
			rerr = fmt.Errorf("the edit would also change other keys (internal error, please report)")
		}
	}
	if rerr != nil {
		t.rollback(t.docs)
		return "", fmt.Errorf("%v — change rolled back", rerr)
	}
	return summary, nil
}

func (t *tx) set(key string, info KeyInfo, value string) (string, any, error) {
	var rendered string
	var want any
	if err := CheckValue(key, value); err != nil {
		return "", nil, err
	}
	switch info.Kind {
	case KindString, KindText:
		if info.Kind == KindString && strings.Contains(value, "\n") {
			return "", nil, fmt.Errorf("%s is a one-line value", key)
		}
		rendered, want = QuoteTOML(value), value
		if info.Kind == KindText {
			rendered = renderText(value)
			if strings.HasPrefix(rendered, "'''") {
				want = strings.TrimRight(value, "\n") + "\n"
			}
		}
	case KindEnum:
		if !contains(info.Choices, value) {
			return "", nil, fmt.Errorf("%s must be one of %s", key, strings.Join(info.Choices, ", "))
		}
		rendered, want = QuoteTOML(value), value
	case KindList, KindMulti:
		items, err := ParseList(value)
		if err != nil {
			return "", nil, err
		}
		if info.Kind == KindMulti {
			for _, it := range items {
				if !contains(info.Choices, it) {
					hint := ""
					if r, ok := info.Deprecated[it]; ok {
						hint = fmt.Sprintf(" (deprecated: use %s)", r)
					}
					return "", nil, fmt.Errorf("%q is not a valid %s value%s; choose from %s", it, key, hint, strings.Join(info.Choices, ", "))
				}
			}
		}
		_, leaf := splitKey(key)
		rendered = renderList(items, len(leaf))
		w := make([]any, len(items))
		for i, s := range items {
			w[i] = s
		}
		want = w
	case KindBool:
		if value != "true" && value != "false" {
			return "", nil, fmt.Errorf("%s must be true or false", key)
		}
		rendered, want = value, value == "true"
	case KindRepos:
		var rs []Repo
		for _, part := range strings.Split(value, ",") {
			if strings.TrimSpace(part) == "" {
				continue
			}
			r, err := ParseRepo(part)
			if err != nil {
				return "", nil, err
			}
			rs = append(rs, r)
		}
		rendered = renderRepos(rs)
	default:
		return "", nil, fmt.Errorf("%s cannot be set as one value — use `add`/`unset` on its entries", key)
	}

	defs := t.defining(key)
	if len(defs) == 0 {
		section, leaf := splitKey(key)
		if strings.HasSuffix(section, "]") {
			if _, _, ok := t.table(section); !ok {
				return "", nil, fmt.Errorf("no such entry %s", section)
			}
		}
		t.insertKey(section, leaf, rendered)
		return fmt.Sprintf("added %s = %s", key, oneLine(rendered)), want, nil
	}
	last := defs[len(defs)-1]
	d, kv := last.d, last.kv
	d.replace(kv.ValStart, kv.ValEnd, rendered)
	isArray := info.Kind == KindList || info.Kind == KindMulti || info.Kind == KindRepos
	if isArray && len(defs) > 1 && !kv.Bang {
		d.replace(kv.KeyStart, kv.KeyEnd, QuoteTOML(kv.Leaf+"!"))
		return fmt.Sprintf("set %s in %s (as %s! — replaces the earlier files' lists)", key, filepath.Base(d.path), kv.Leaf), want, nil
	}
	return fmt.Sprintf("set %s = %s in %s", key, oneLine(rendered), filepath.Base(d.path)), want, nil
}

func (t *tx) unset(key string) (string, error) {
	if strings.HasSuffix(key, "]") {
		d, tb, ok := t.table(key)
		if !ok {
			return "", fmt.Errorf("no such entry %s", key)
		}
		end := tb.LastKVEnd
		for end < len(d.text) && d.text[end] == '\n' {
			end++
		}
		d.replace(tb.HdrStart, end, "")
		return fmt.Sprintf("removed %s from %s", key, filepath.Base(d.path)), nil
	}
	defs := t.defining(key)
	if len(defs) == 0 {
		return "", fmt.Errorf("%s is not set", key)
	}
	// Remove back to front so earlier offsets in the same doc stay valid.
	for i := len(defs) - 1; i >= 0; i-- {
		d, kv := defs[i].d, defs[i].kv
		d.replace(kv.LineStart, kv.LineEnd, "")
	}
	return fmt.Sprintf("removed %s (%d place(s))", key, len(defs)), nil
}

func (t *tx) add(key string, info KeyInfo, value string) (string, error) {
	switch info.Kind {
	case KindList, KindMulti:
		items, err := ParseList(value)
		if err != nil {
			return "", err
		}
		if len(items) == 0 {
			return "", fmt.Errorf("nothing to add")
		}
		merged := t.mergedStrings(key)
		var fresh []string
		for _, it := range items {
			if info.Kind == KindMulti && !contains(info.Choices, it) {
				return "", fmt.Errorf("%q is not a valid %s value; choose from %s", it, key, strings.Join(info.Choices, ", "))
			}
			if !contains(merged, it) && !contains(fresh, it) {
				fresh = append(fresh, it)
			}
		}
		if len(fresh) == 0 {
			return "", fmt.Errorf("already present: %s", strings.Join(items, ", "))
		}
		defs := t.defining(key)
		if len(defs) == 0 {
			section, leaf := splitKey(key)
			t.insertKey(section, leaf, renderList(fresh, len(leaf)))
		} else {
			last := defs[len(defs)-1]
			v, err := fileValue(last.d.text, last.kv)
			if err != nil {
				return "", err
			}
			cur := append(toStrings(v), fresh...)
			last.d.replace(last.kv.ValStart, last.kv.ValEnd, renderList(cur, len(last.kv.Leaf)))
		}
		return fmt.Sprintf("added %s to %s", strings.Join(fresh, ", "), key), nil
	case KindRepos:
		r, err := ParseRepo(value)
		if err != nil {
			return "", err
		}
		defs := t.defining(key)
		if len(defs) == 0 {
			section, leaf := splitKey(key)
			t.insertKey(section, leaf, renderRepos([]Repo{r}))
		} else {
			last := defs[len(defs)-1]
			v, err := fileValue(last.d.text, last.kv)
			if err != nil {
				return "", err
			}
			rs := toRepos(v)
			for _, x := range rs {
				if x.Name == r.Name {
					return "", fmt.Errorf("repo %q already exists", r.Name)
				}
			}
			last.d.replace(last.kv.ValStart, last.kv.ValEnd, renderRepos(append(rs, r)))
		}
		return fmt.Sprintf("added repo %s → %s", r.Name, r.Server), nil
	case KindFiles:
		fm, err := ParseFileMap(value)
		if err != nil {
			return "", err
		}
		block := fmt.Sprintf("[[files]]\nsrc  = %s\ndst  = %s\nmode = %s\n", QuoteTOML(fm.Src), QuoteTOML(fm.Dst), QuoteTOML(fm.Mode))
		t.appendTable("files", block)
		return fmt.Sprintf("mapped overlay/%s → %s (%s)", fm.Src, fm.Dst, fm.Mode), nil
	case KindLayers:
		l, err := ParseLayer(value)
		if err != nil {
			return "", err
		}
		for _, d := range t.docs {
			for _, kv := range d.sc.kvs {
				if strings.HasPrefix(kv.Full, "layers[") && kv.Leaf == "name" {
					if v, err := fileValue(d.text, kv); err == nil && v == l.Name {
						return "", fmt.Errorf("layer %q already exists", l.Name)
					}
				}
			}
		}
		t.appendTable("layers", renderLayer(l))
		return fmt.Sprintf("added layer %s (%s)", l.Name, l.Distro), nil
	case KindHookTable:
		return "", fmt.Errorf("use `set hooks.<name> <script-or-path>` to add a hook")
	}
	return "", fmt.Errorf("%s is not a list — use `set`", key)
}

// appendTable adds a [[name]] block after the last one, or at the end.
func (t *tx) appendTable(name, block string) {
	var lastDoc *doc
	var lastTb tableSpan
	for _, d := range t.docs {
		for _, tb := range d.sc.tables {
			if tb.AoT && strings.HasPrefix(tb.Name, name+"[") {
				lastDoc, lastTb = d, tb
			}
		}
	}
	if lastDoc != nil {
		at := lastTb.LastKVEnd
		lastDoc.replace(at, at, ensureNL(lastDoc.text[:at])+"\n"+block)
		return
	}
	d := t.docs[len(t.docs)-1]
	d.text += ensureNL(d.text) + "\n" + block
}

func (t *tx) rm(key string, info KeyInfo, value string) (string, error) {
	value = strings.TrimSpace(value)
	switch info.Kind {
	case KindList, KindMulti, KindRepos:
		defs := t.defining(key)
		removed := 0
		for i := len(defs) - 1; i >= 0; i-- {
			d, kv := defs[i].d, defs[i].kv
			v, err := fileValue(d.text, kv)
			if err != nil {
				return "", err
			}
			var rendered string
			if info.Kind == KindRepos {
				var keep []Repo
				for _, r := range toRepos(v) {
					if r.Name == value {
						removed++
						continue
					}
					keep = append(keep, r)
				}
				rendered = renderRepos(keep)
			} else {
				var keep []string
				for _, s := range toStrings(v) {
					if s == value {
						removed++
						continue
					}
					keep = append(keep, s)
				}
				if keep == nil {
					keep = []string{}
				}
				rendered = renderList(keep, len(kv.Leaf))
			}
			d.replace(kv.ValStart, kv.ValEnd, rendered)
		}
		if removed == 0 {
			return "", fmt.Errorf("%q is not in %s", value, key)
		}
		return fmt.Sprintf("removed %s from %s", value, key), nil
	case KindFiles, KindLayers:
		// rm files <src|index>, rm layers <name|index>
		table, leaf := "files", "src"
		if info.Kind == KindLayers {
			table, leaf = "layers", "name"
		}
		if n, err := strconv.Atoi(value); err == nil {
			return t.unset(fmt.Sprintf("%s[%d]", table, n))
		}
		for _, d := range t.docs {
			for _, kv := range d.sc.kvs {
				if strings.HasPrefix(kv.Full, table+"[") && kv.Leaf == leaf {
					if v, err := fileValue(d.text, kv); err == nil && v == value {
						sec, _ := splitKey(kv.Full)
						return t.unset(sec)
					}
				}
			}
		}
		return "", fmt.Errorf("no [[%s]] entry with %s %q", table, leaf, value)
	}
	return "", fmt.Errorf("%s is not a list — use `unset`", key)
}

func (t *tx) mergedStrings(key string) []string {
	var all []string
	for _, def := range t.defining(key) {
		if v, err := fileValue(def.d.text, def.kv); err == nil {
			if def.kv.Bang {
				all = nil
			}
			all = append(all, toStrings(v)...)
		}
	}
	return all
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 60 {
		s = s[:57] + "…"
	}
	return s
}

func cmdEdit(op string, args []string) error {
	need := 3
	if op == "unset" {
		need = 2
	}
	if len(args) != need {
		if op == "unset" {
			return fmt.Errorf("usage: %s <path> <key>", op)
		}
		return fmt.Errorf("usage: %s <path> <key> <value>", op)
	}
	val := ""
	if need == 3 {
		val = args[2]
	}
	msg, err := Edit(args[0], op, args[1], val)
	if err != nil {
		return err
	}
	fmt.Println(msg)
	return nil
}

// dropPath deletes the value at a dotted key; an indexed segment ("files[1]")
// drops the whole array, since removing one entry shifts the others.
func dropPath(m map[string]any, key string) {
	parts := strings.Split(key, ".")
	cur := m
	for i, p := range parts {
		if j := strings.IndexByte(p, '['); j > 0 {
			delete(cur, p[:j])
			return
		}
		if i == len(parts)-1 {
			delete(cur, p)
			return
		}
		next, ok := cur[p].(map[string]any)
		if !ok {
			return
		}
		cur = next
	}
	_ = cur
}

// pruneEmpty removes empty tables, so "[pacman] created for one key, then
// that key dropped" compares equal to "no [pacman]".
func pruneEmpty(m map[string]any) {
	for k, v := range m {
		if mm, ok := v.(map[string]any); ok {
			pruneEmpty(mm)
			if len(mm) == 0 {
				delete(m, k)
			}
		}
	}
}
