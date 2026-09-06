#!/usr/bin/env bash
# The build pipeline: config -> profile -> local packages -> mkarchiso -> ISO.
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"
source "$(dirname "${BASH_SOURCE[0]}")/profile.sh"
source "$(dirname "${BASH_SOURCE[0]}")/pkgbuild.sh"

# szmelc_build [fs|iso|all]
szmelc_build() {
  local stage="${1:-all}"
  need mkarchiso
  need go

  log "config: $CONFIG"
  szc validate "$CONFIG" || die "validation failed (see red items above); fix or run 'make build STRICT=0' is not a thing — fix the config"

  build_profile
  build_local_packages

  # on_build hook — runs after the profile is assembled, before mkarchiso.
  local ob; ob="$(szc emit "$CONFIG" hook on_build || true)"
  if [[ -n "$ob" ]]; then
    log "hook: on_build"
    ( set -euo pipefail
      eval "$(szc emit "$CONFIG" env)"
      export TARGET="$PROFILE_DIR/airootfs"
      eval "$ob" )
  fi

  # mkarchiso records completed stages inside work/ and skips them on re-run.
  # For a config-driven toolkit that is a correctness hazard (a changed config
  # would be silently ignored), so every build starts from a clean work dir.
  rmrf "$WORK"
  mkdir -p "$WORK" "$OUT"
  local mode
  case "$stage" in
    fs)  mode=(-r) ;;          # produce the rootfs artifact only
    iso|all) mode=() ;;
    *) die "unknown build stage: $stage" ;;
  esac

  log "mkarchiso (rootless): -w $WORK -o $OUT"
  local t0 t1
  t0=$(date +%s)
  mkarchiso -v "${mode[@]}" -w "$WORK" -o "$OUT" "$PROFILE_DIR"
  t1=$(date +%s)

  local iso; iso="$(ls -t "$OUT"/*.iso 2>/dev/null | head -1 || true)"
  if [[ -n "$iso" ]]; then
    ok "ISO: $iso ($(du -h "$iso" | cut -f1), $((t1 - t0))s)"
  else
    ok "rootfs artifact built in $WORK ($((t1 - t0))s)"
  fi
}
