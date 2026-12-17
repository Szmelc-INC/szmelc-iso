#!/usr/bin/env bash
# squash / unsquash helpers, plus folding an existing squashfs into the overlay.
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

# szmelc_squash <src-dir> [out.sfs]
szmelc_squash() {
  need mksquashfs
  local src="${1:?usage: make squash SRC=<dir> [SFS=<out>]}"
  local out="${2:-$OUT/$(basename "$src").sfs}"
  [[ -d "$src" ]] || die "not a directory: $src"
  mkdir -p "$(dirname "$out")"
  log "mksquashfs $src -> $out"
  mksquashfs "$src" "$out" -noappend -comp zstd -Xcompression-level 19
  ok "$out ($(du -h "$out" | cut -f1))"
}

# szmelc_unsquash <img.sfs> [dest-dir]
szmelc_unsquash() {
  need unsquashfs
  local img="${1:?usage: make unsquash SFS=<img> [DEST=<dir>]}"
  local dest="${2:-$BUILD_CACHE/unsquash/$(basename "${img%.*}")}"
  [[ -f "$img" ]] || die "not a file: $img"
  rm -rf "$dest"; mkdir -p "$dest"
  log "unsquashfs $img -> $dest"
  unsquashfs -f -d "$dest" "$img"
  ok "$dest"
}

# szmelc_fold_squashfs <img.sfs> [subpath]
# Unpack an existing squashfs (e.g. lifted from another ISO) straight into the
# profile overlay so its content ships in this build's airootfs.
szmelc_fold_squashfs() {
  need unsquashfs
  local img="${1:?usage: make fold SFS=<img> [SUB=<path-in-image>]}"
  local sub="${2:-}"
  [[ -f "$img" ]] || die "not a file: $img"
  local tmp; tmp="$(mktemp -d)"
  unsquashfs -f -d "$tmp" "$img" ${sub:+"$sub"}
  mkdir -p "$PROJECT/overlay"
  cp -a "$tmp/${sub}/." "$PROJECT/overlay/"
  rm -rf "$tmp"
  ok "folded $(basename "$img")${sub:+/$sub} into overlay/"
}
