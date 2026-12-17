#!/usr/bin/env bash
# Two things the Go tests cannot check from inside their own package:
#
#  1. Every action the TUI offers is a real, invokable make target — the
#     DESIGN.md Phase 3 criterion is literally "every action maps 1:1 to a
#     working make/CLI command", so it is asserted against make itself.
#  2. A config split across config.d/ produces the same archiso profile as the
#     equivalent single file (Phase 2: "still produces a bootable ISO" — the
#     profile is what determines that, and comparing it takes seconds where
#     building two ISOs takes twelve minutes).
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN="$ROOT/build/szmelc-iso"
export SZMELC_ROOT="$ROOT"

fails=0
ok()   { printf '  ok   %s\n' "$1"; }
fail() { printf '  FAIL %s\n       %s\n' "$1" "${2:-}"; fails=$((fails + 1)); }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# --- 1. every TUI action is a real make target ---------------------------
if [[ ! -x "$BIN" ]]; then
  echo "  skip  binary not built (run: make bin)"
else
  mapfile -t actions < <("$BIN" --share "$ROOT" actions)
  if (( ${#actions[@]} == 0 )); then
    fail "TUI exposes at least one action" "--list-actions printed nothing"
  else
    missing=()
    for a in "${actions[@]}"; do
      # -n is a dry run: it resolves the target without executing the recipe.
      if ! make -C "$ROOT" -n "$a" >/dev/null 2>&1; then
        missing+=("$a")
      fi
    done
    if (( ${#missing[@]} )); then
      fail "every TUI action is a working make target" "not runnable: ${missing[*]}"
    else
      ok "all ${#actions[@]} TUI actions are working make targets"
    fi
  fi

  # ...and nothing documented in `make help` is missing from the menu.
  mapfile -t helped < <(make -C "$ROOT" help 2>/dev/null \
    | sed 's/\x1b\[[0-9;]*m//g' \
    | awk '/^  [a-z][a-z0-9_-]*  / {print $1}')
  absent=()
  for h in "${helped[@]}"; do
    printf '%s\n' "${actions[@]}" | grep -qx "$h" || absent+=("$h")
  done
  if (( ${#absent[@]} )); then
    fail "action menu covers every documented target" "missing: ${absent[*]}"
  else
    ok "action menu covers all ${#helped[@]} targets from make help"
  fi
fi

# --- 1b. every CLI command has working help --------------------------------
if [[ -x "$BIN" ]]; then
  mapfile -t cmds < <(NO_COLOR=1 "$BIN" --help | awk '/^[A-Z].*:$/ {sec=$0; next} /^  [a-z]/ && sec != "Flags:" && sec != "Global flags:" {print $1}')
  bad=()
  for c in "${cmds[@]}"; do
    NO_COLOR=1 "$BIN" "$c" --help >/dev/null 2>&1 || bad+=("$c")
  done
  if (( ${#bad[@]} )); then
    fail "every CLI command prints --help" "broken: ${bad[*]}"
  else
    ok "all ${#cmds[@]} CLI commands print --help"
  fi
  # docs topics referenced by diagnoses exist
  missing=()
  for t in $(grep -oE 'Doc: +"[a-z-]+"' "$ROOT/internal/diagnose/diagnose.go" | grep -oE '"[a-z-]+"' | tr -d '"' | sort -u); do
    "$BIN" docs "$t" --raw >/dev/null 2>&1 || missing+=("$t")
  done
  if (( ${#missing[@]} )); then
    fail "every docs topic a diagnosis points to exists" "missing: ${missing[*]}"
  else
    ok "every docs topic referenced by diagnoses exists"
  fi
fi

# --- 2. config.d/ and the single file yield the same profile -------------
"$BIN" engine split \
  "$ROOT/examples/base/szmelc.toml" "$TMP/cd" >/dev/null 2>&1

if make -C "$ROOT" profile CONFIG="$ROOT/examples/base/szmelc.toml" \
     PROFILE_DIR="$TMP/p-single" >/dev/null 2>&1 &&
   make -C "$ROOT" profile CONFIG="$TMP/cd" \
     PROFILE_DIR="$TMP/p-split" >/dev/null 2>&1; then
  # -I '^#' ignores the generated header comment, which names the source
  # files and therefore legitimately differs between the two forms.
  # --no-dereference: the releng profile ships symlinks that only resolve
  # inside the built rootfs, so they must be compared as links.
  if diff -r --no-dereference -I '^#' \
       "$TMP/p-single" "$TMP/p-split" >"$TMP/profile.diff" 2>&1; then
    ok "config.d/ produces a byte-identical archiso profile"
  else
    fail "config.d/ produces the same profile" "$(head -5 "$TMP/profile.diff")"
  fi
else
  fail "profile builds from both config forms" "make profile failed"
fi

echo
if (( fails )); then
  echo "$fails test(s) failed"
  exit 1
fi
echo "all action/profile tests passed"
