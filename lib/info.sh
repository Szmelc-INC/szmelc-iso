#!/usr/bin/env bash
# `make info` — consolidated report on the current config + build state.
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

_hsize() { du -sh "$1" 2>/dev/null | cut -f1 || echo '-'; }

szmelc_info() {
  echo "SzmelcISO — status"
  echo "=================="
  echo
  echo "config source(s):"
  resolved_sources | sed 's/^/  /'
  echo
  local name label arch
  name="$(szc get "$CONFIG" os.name 2>/dev/null || echo '?')"
  label="$(szc get "$CONFIG" os.label 2>/dev/null || echo '?')"
  arch="$(szc get "$CONFIG" os.arch 2>/dev/null || echo '?')"
  printf "  os.name    %s\n  os.label   %s\n  os.arch    %s\n" "$name" "$label" "$arch"
  echo "  bootmodes  $(szc emit "$CONFIG" bootmodes 2>/dev/null || echo '?')"
  echo "  packages   $(szc emit "$CONFIG" packages 2>/dev/null | grep -c . || echo 0) repo" \
       "+ $(szc emit "$CONFIG" local-packages 2>/dev/null | grep -c . || echo 0) local"
  echo "  overlay    $(szc emit "$CONFIG" files 2>/dev/null | grep -c . || echo 0) mapped file(s)"
  echo
  echo "paths:"
  printf "  profile/   %s  (%s)\n" "$PROFILE_DIR" "$(_hsize "$PROFILE_DIR")"
  printf "  work/      %s  (%s)\n" "$WORK" "$(_hsize "$WORK")"
  printf "  out/       %s  (%s)\n" "$OUT" "$(_hsize "$OUT")"
  echo
  local iso; iso="$(ls -t "$OUT"/*.iso 2>/dev/null | head -1 || true)"
  if [[ -n "$iso" ]]; then
    echo "last ISO:"
    printf "  %s\n  %s   %s\n" "$(basename "$iso")" "$(du -h "$iso" | cut -f1)" \
      "$(date -r "$iso" '+%Y-%m-%d %H:%M')"
  else
    echo "last ISO:  (none built yet)"
  fi
}
