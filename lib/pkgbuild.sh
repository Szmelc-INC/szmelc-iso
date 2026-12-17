#!/usr/bin/env bash
# Build the packages listed in pacman.local_packages and drop them into a local
# repo that the profile's pacman.conf points at.
#
# Phase-1 scope: build with plain `makepkg` in the current environment. A clean
# chroot build (devtools / mkarchroot) is the Phase-2 improvement — it needs
# root, which the rootless build path deliberately avoids. Packages with no
# external makedepends (the szmelc-welcome case) build fine here.
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

build_local_packages() {
  local locals; locals="$(szc emit "$CONFIG" local-packages || true)"
  [[ -n "$locals" ]] || { log "no local_packages"; return 0; }

  need makepkg
  need repo-add
  rm -rf "$LOCALREPO"
  mkdir -p "$LOCALREPO"

  local name pbdir
  while read -r name; do
    [[ -n "$name" ]] || continue
    pbdir="$PROJECT/pkgbuilds/$name"
    [[ -f "$pbdir/PKGBUILD" ]] || die "local package '$name' has no pkgbuilds/$name/PKGBUILD"

    log "building local package: $name"
    (
      cd "$pbdir"
      # -C clean, -f force overwrite; skip signature checks for local sources.
      PKGDEST="$LOCALREPO" PKGEXT='.pkg.tar.zst' makepkg -Cf --skippgpcheck --nodeps
    ) || {
      # Retry allowing dependency resolution if the no-deps build failed.
      warn "no-deps build failed for $name, retrying with -s"
      ( cd "$pbdir" && PKGDEST="$LOCALREPO" makepkg -Cfs --skippgpcheck )
    }
  done <<< "$locals"

  log "indexing local repo"
  ( cd "$LOCALREPO" && repo-add -q szmelc-local.db.tar.gz ./*.pkg.tar.zst )
  ok "local repo: $LOCALREPO"
}
