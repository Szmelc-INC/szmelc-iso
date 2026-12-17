#!/usr/bin/env bash
# Shared helpers for every lib/*.sh script. Source this first.
set -euo pipefail

# --- paths -----------------------------------------------------------------
# ROOT    = the toolkit (this lib/ + Makefile). Read-only once installed.
# PROJECT = the user's tree around the config: overlay/, pkgbuilds/, hooks/,
#           and the build outputs work/, out/, profile/, .build-cache/.
# szmelc-iso exports both; standalone `make` derives PROJECT from the config.
ROOT="${ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
export ROOT

CONFIG="${CONFIG:-$ROOT/examples/base/szmelc.toml}"   # file or config.d/ dir

# The one binary: engine (`szmelc-iso config …`), CLI and TUI. Prefer the
# caller's, then a dev build in the checkout, then PATH.
if [[ -z "${SZMELC_BIN:-}" ]]; then
  if [[ -x "$ROOT/build/szmelc-iso" ]]; then SZMELC_BIN="$ROOT/build/szmelc-iso"
  else SZMELC_BIN="$(command -v szmelc-iso || echo "$ROOT/build/szmelc-iso")"; fi
fi
export CONFIG SZMELC_BIN

# --- logging -------------------------------------------------------------
_c() { [[ -t 2 && -z "${NO_COLOR:-}" ]] && printf '\033[%sm' "$1" >&2 || true; }
log()  { _c '1;34'; printf '::' >&2; _c 0; printf ' %s\n' "$*" >&2; }
ok()   { _c '1;32'; printf ' ok' >&2; _c 0; printf ' %s\n' "$*" >&2; }
warn() { _c '1;33'; printf '  !' >&2; _c 0; printf ' %s\n' "$*" >&2; }
die()  { _c '1;31'; printf '!!' >&2; _c 0; printf ' %s\n' "$*" >&2; exit 1; }

need() { command -v "$1" >/dev/null 2>&1 || die "missing required tool: $1"; }

# rmrf: remove paths that a rootless mkarchiso left owned by mapped sub-uids.
# Falls back to a plain rm for anything we do own.
rmrf() {
  local p
  for p in "$@"; do
    [[ -e "$p" ]] || continue
    rm -rf "$p" 2>/dev/null && continue
    unshare --map-auto --map-root-user -- rm -rf "$p" 2>/dev/null \
      || die "could not remove $p (try: unshare --map-auto --map-root-user -- rm -rf $p)"
  done
}

# szc: call the config engine, building it on first use in a dev checkout.
szc() {
  if [[ ! -x "$SZMELC_BIN" ]]; then
    [[ -f "$ROOT/go.mod" ]] || die "szmelc-iso binary not found (looked for $SZMELC_BIN); is the package installed?"
    log "building szmelc-iso"
    ( cd "$ROOT" && go build -o build/szmelc-iso ./cmd/szmelc-iso ) \
      || die "could not build szmelc-iso (is Go installed?)"
  fi
  SZMELC_PROJECT="$PROJECT" "$SZMELC_BIN" engine "$@"
}

PROJECT="${PROJECT:-}"
if [[ -z "$PROJECT" ]]; then
  PROJECT="$(szc project "$CONFIG")" || die "cannot determine the project dir for $CONFIG"
fi
PROFILE_DIR="${PROFILE_DIR:-$PROJECT/profile}"
WORK="${WORK:-$PROJECT/work}"
OUT="${OUT:-$PROJECT/out}"
BUILD_CACHE="${BUILD_CACHE:-$PROJECT/.build-cache}"
LOCALREPO="$BUILD_CACHE/localrepo"
ARCHISO_BASE="${ARCHISO_BASE:-/usr/share/archiso/configs/releng}"
export PROJECT PROFILE_DIR WORK OUT BUILD_CACHE LOCALREPO ARCHISO_BASE

# szmelc_clean [dist]: remove build scratch (and outputs, for dist).
szmelc_clean() {
  if [[ "${1:-}" == dist ]]; then
    rmrf "$WORK" "$PROFILE_DIR" "$OUT" "$BUILD_CACHE"
    ok "removed work/ profile/ out/ .build-cache/ under $PROJECT"
  else
    rmrf "$WORK" "$PROFILE_DIR"
    ok "removed work/ and profile/ under $PROJECT"
  fi
}

# resolved_sources: newline list of the actual TOML files behind $CONFIG.
resolved_sources() {
  if [[ -d "$CONFIG" ]]; then
    find "$CONFIG" -maxdepth 1 -name '*.toml' | sort
  else
    printf '%s\n' "$CONFIG"
  fi
}

# config_dir: directory that hook file paths are resolved against.
config_dir() {
  [[ -d "$CONFIG" ]] && echo "$CONFIG" || dirname "$CONFIG"
}
