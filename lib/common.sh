#!/usr/bin/env bash
# Shared helpers for every lib/*.sh script. Source this first.
set -euo pipefail

# --- paths -----------------------------------------------------------------
# ROOT is the toolkit checkout. Everything else is relative to it so the
# scripts work no matter where they are invoked from.
ROOT="${ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
export ROOT

CONFIG="${CONFIG:-$ROOT/examples/base/szmelc.toml}"   # file or config.d/ dir
PROFILE_DIR="${PROFILE_DIR:-$ROOT/profile}"
WORK="${WORK:-$ROOT/work}"
OUT="${OUT:-$ROOT/out}"
BUILD_CACHE="${BUILD_CACHE:-$ROOT/.build-cache}"
LOCALREPO="$BUILD_CACHE/localrepo"
ARCHISO_BASE="${ARCHISO_BASE:-/usr/share/archiso/configs/releng}"
SZMELC_CONFIG_BIN="${SZMELC_CONFIG_BIN:-$ROOT/bin/szmelc-config/szmelc-config}"

export CONFIG PROFILE_DIR WORK OUT BUILD_CACHE LOCALREPO ARCHISO_BASE SZMELC_CONFIG_BIN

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

# szc: call the config engine, building it on first use.
szc() {
  if [[ ! -x "$SZMELC_CONFIG_BIN" ]]; then
    log "building szmelc-config"
    ( cd "$ROOT/bin/szmelc-config" && GOFLAGS=-mod=mod go build -o szmelc-config . ) \
      || die "could not build szmelc-config"
  fi
  SZMELC_ROOT="$ROOT" "$SZMELC_CONFIG_BIN" "$@"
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
