#!/usr/bin/env bash
# Merge-semantics test for the config engine (szmelc-iso engine). Exercises the three rules from
# DESIGN.md that the anchor config alone cannot: array append, the `key!`
# replace marker, and scalar last-write-wins across config.d/ files.
#
#   ./tests/merge_test.sh          (or: make check)
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN="$ROOT/build/szmelc-iso"
[[ -x "$BIN" ]] || { echo "build the binary first: make bin"; exit 2; }
B="$BIN engine"
export SZMELC_ROOT="$ROOT"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

fails=0
check() { # check <label> <expected> <actual>
  if [[ "$2" == "$3" ]]; then
    printf '  ok   %s\n' "$1"
  else
    printf '  FAIL %s\n       want: %s\n       got:  %s\n' "$1" "$2" "$3"
    fails=$((fails + 1))
  fi
}

# --- 1. arrays append, scalars last-wins ---------------------------------
mkdir -p "$TMP/append"
cat > "$TMP/append/10-a.toml" <<'EOF'
[os]
name = "First"
arch = "x86_64"
[pacman]
packages = ["a", "b"]
EOF
cat > "$TMP/append/20-b.toml" <<'EOF'
[os]
name = "Second"
[pacman]
packages = ["c"]
EOF

check "arrays append across files" \
  "a b c" "$($B emit "$TMP/append" packages | tr '\n' ' ' | sed 's/ $//')"
check "scalars: last write wins" \
  "Second" "$($B get "$TMP/append" os.name)"

# --- 2. the `key!` replace marker ----------------------------------------
mkdir -p "$TMP/replace"
cp "$TMP/append/10-a.toml" "$TMP/replace/10-a.toml"
# NOTE: "!" is not a legal bare-key character in TOML, so the replace marker
# is written as a quoted key. `"packages!"` and `packages!` mean the same
# thing to this engine; only the former parses.
cat > "$TMP/replace/20-b.toml" <<'EOF'
[pacman]
"packages!" = ["c"]
EOF

check "key! replaces instead of appending" \
  "c" "$($B emit "$TMP/replace" packages | tr '\n' ' ' | sed 's/ $//')"

out="$(NO_COLOR=1 $B validate "$TMP/replace" 2>&1)"
check "key! is not reported as an unknown key" \
  "0 red" "$(grep -o '[0-9]* red' <<<"$out")"

# --- 3. tables deep-merge ------------------------------------------------
mkdir -p "$TMP/deep"
cat > "$TMP/deep/10-a.toml" <<'EOF'
[os]
name = "Deep"
arch = "x86_64"
EOF
cat > "$TMP/deep/20-b.toml" <<'EOF'
[os]
label = "DEEP"
EOF

check "tables deep-merge (earlier key survives)" "Deep" "$($B get "$TMP/deep" os.name)"
check "tables deep-merge (later key added)"      "DEEP" "$($B get "$TMP/deep" os.label)"

# --- 4. split/merge round-trip is lossless -------------------------------
$B split "$ROOT/examples/base/szmelc.toml" "$TMP/split" >/dev/null 2>&1
check "split -> merge preserves the package list" \
  "$($B emit "$ROOT/examples/base/szmelc.toml" packages | tr '\n' ' ')" \
  "$($B emit "$TMP/split" packages | tr '\n' ' ')"
check "split -> merge preserves [[files]]" \
  "$($B emit "$ROOT/examples/base/szmelc.toml" files)" \
  "$($B emit "$TMP/split" files)"

# --- 5. the seeded broken configs still behave ---------------------------
NO_COLOR=1 $B validate "$ROOT/examples/broken-red/szmelc.toml" >/dev/null 2>&1
check "broken-red exits non-zero" "1" "$?"
NO_COLOR=1 $B validate "$ROOT/examples/broken-yellow/szmelc.toml" >/dev/null 2>&1
check "broken-yellow exits zero" "0" "$?"

# --- 6. help + consistent exit codes (0 ok / 1 runtime / 2 usage) ----
help_out="$($B --help)"; check "--help exits zero" "0" "$?"
for cmd in resolve merge split get validate outline project set unset add rm emit; do
  grep -qw "$cmd" <<<"$help_out"; check "help documents $cmd" "0" "$?"
done
grep -q "^Exit codes:" <<<"$help_out"; check "help documents exit codes" "0" "$?"
$B >/dev/null 2>&1; check "no args exits 2" "2" "$?"
$B bogus >/dev/null 2>&1; check "unknown command exits 2" "2" "$?"
$B get only-one-arg >/dev/null 2>&1; check "bad arg count exits 2" "2" "$?"
$B emit "$TMP/append" bogus >/dev/null 2>&1; check "unknown emit target exits 2" "2" "$?"
$B get "$TMP/nope.toml" os.name >/dev/null 2>&1; check "missing file exits 1" "1" "$?"

echo
if (( fails )); then
  echo "$fails test(s) failed"
  exit 1
fi
echo "all merge/validate tests passed"
