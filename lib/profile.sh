#!/usr/bin/env bash
# Assemble $PROFILE_DIR: a ready-to-build archiso profile derived from $CONFIG.
#
# Strategy (per DESIGN.md "thin layer over archiso, never a leaky reinvention"):
# start from the stock releng profile, then overwrite only the pieces the config
# owns — profiledef.sh, packages, pacman.conf repos, the [[files]] overlay, the
# hook artifacts, and the serial console needed by `make test`.
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

build_profile() {
  need mkarchiso
  [[ -d "$ARCHISO_BASE" ]] || die "archiso base profile not found: $ARCHISO_BASE (install 'archiso')"

  log "assembling profile from $ARCHISO_BASE"
  rm -rf "$PROFILE_DIR"
  mkdir -p "$PROFILE_DIR"
  cp -a "$ARCHISO_BASE/." "$PROFILE_DIR/"

  # --- profiledef.sh -----------------------------------------------------
  szc emit "$CONFIG" profiledef > "$PROFILE_DIR/profiledef.sh"
  ok "profiledef.sh"

  # --- packages --------------------------------------------------------
  # mkinitcpio-archiso is what makes the image a *live* medium; always include.
  # Boot loaders named in os.bootmodes pull in their own required package
  # (archiso's profile validation is strict about this).
  local bootmodes; bootmodes="$(szc emit "$CONFIG" bootmodes)"
  {
    szc emit "$CONFIG" packages
    szc emit "$CONFIG" local-packages     # pulled from the file:// local repo
    echo mkinitcpio
    echo mkinitcpio-archiso
    case "$bootmodes" in *syslinux*) echo syslinux ;; esac
    case "$bootmodes" in *grub*)     echo grub ;; esac
  } | awk 'NF && !seen[$0]++' > "$PROFILE_DIR/packages.x86_64"
  ok "packages.x86_64 ($(wc -l < "$PROFILE_DIR/packages.x86_64") packages)"

  _profile_pacman_conf
  _profile_files
  _profile_hooks
  _profile_serial_console

  ok "profile ready at $PROFILE_DIR"
}

# Append configured repos (and the local repo, if used) to the profile's
# build-time pacman.conf.
_profile_pacman_conf() {
  local conf="$PROFILE_DIR/pacman.conf"
  local repos; repos="$(szc emit "$CONFIG" repos || true)"
  local locals; locals="$(szc emit "$CONFIG" local-packages || true)"

  if [[ -n "$repos" ]]; then
    { echo; echo "# --- repos from $CONFIG ---"; } >> "$conf"
    while IFS=$'\t' read -r name server; do
      [[ -n "$name" ]] || continue
      { echo "[$name]"; echo "Server = $server"; echo "SigLevel = Optional TrustAll"; echo; } >> "$conf"
      log "repo: $name -> $server"
    done <<< "$repos"
  fi

  if [[ -n "$locals" ]]; then
    { echo; echo "# --- local packages built by this toolkit ---"
      echo "[szmelc-local]"
      echo "Server = file://$LOCALREPO"
      echo "SigLevel = Optional TrustAll"
      echo; } >> "$conf"
    log "repo: szmelc-local -> file://$LOCALREPO"
  fi
}

# Materialize [[files]] into the profile overlay. This drives archiso's own
# mechanism: one entry = one file under airootfs/ + one file_permissions line
# (the permission line is emitted by szmelc-config into profiledef.sh).
_profile_files() {
  local n=0
  while IFS=$'\t' read -r src dst mode; do
    [[ -n "$src" ]] || continue
    local from="$PROJECT/overlay/$src"
    [[ -f "$from" ]] || die "[[files]] src missing: overlay/$src"
    local to="$PROFILE_DIR/airootfs/${dst#/}"
    mkdir -p "$(dirname "$to")"
    install -m "${mode#0}" "$from" "$to"
    n=$((n+1))
  done < <(szc emit "$CONFIG" files)
  [[ $n -gt 0 ]] && ok "mapped $n overlay file(s)" || true
}

# Hooks -> concrete profile artifacts.
_profile_hooks() {
  local cdir; cdir="$(config_dir)"
  local env_kv; env_kv="$(szc emit "$CONFIG" env)"

  # customize_airootfs: runs inside the chroot as root during build.
  local ca; ca="$(szc emit "$CONFIG" hook customize_airootfs || true)"
  if [[ -n "$ca" ]]; then
    {
      echo '#!/usr/bin/env bash'
      echo 'set -euo pipefail'
      echo '# --- config-derived environment ---'
      echo "$env_kv"
      echo 'export TARGET=/'
      echo '# --- hook body ---'
      echo "$ca"
    } > "$PROFILE_DIR/airootfs/root/customize_airootfs.sh"
    chmod 0755 "$PROFILE_DIR/airootfs/root/customize_airootfs.sh"
    ok "hook: customize_airootfs"
  fi

  # on_first_boot: a run-once systemd unit on the live system.
  local fb; fb="$(szc emit "$CONFIG" hook on_first_boot || true)"
  if [[ -n "$fb" ]]; then
    local unitdir="$PROFILE_DIR/airootfs/etc/systemd/system"
    mkdir -p "$unitdir/multi-user.target.wants"
    {
      echo '#!/usr/bin/env bash'
      echo 'set -euo pipefail'
      echo "$env_kv"
      echo 'export TARGET=/'
      echo "$fb"
      echo 'systemctl disable szmelc-firstboot.service || true'
    } > "$unitdir/szmelc-firstboot.sh"
    chmod 0755 "$unitdir/szmelc-firstboot.sh"
    cat > "$unitdir/szmelc-firstboot.service" <<'UNIT'
[Unit]
Description=SzmelcISO first-boot hook
After=multi-user.target
ConditionFirstBoot=no

[Service]
Type=oneshot
ExecStart=/etc/systemd/system/szmelc-firstboot.sh
RemainAfterExit=yes

[Install]
WantedBy=multi-user.target
UNIT
    ln -sf ../szmelc-firstboot.service "$unitdir/multi-user.target.wants/szmelc-firstboot.service"
    ok "hook: on_first_boot (szmelc-firstboot.service)"
  fi
}

# Add a serial console so `make test` can watch the boot on stdio, and keep the
# graphical console too for real use.
_profile_serial_console() {
  local add='console=ttyS0,115200 console=tty0'
  local f

  # systemd-boot entries
  for f in "$PROFILE_DIR"/efiboot/loader/entries/*.conf; do
    [[ -f "$f" ]] || continue
    if ! grep -q 'console=ttyS0' "$f"; then
      sed -i "s|^\(options .*\)|\1 $add|" "$f"
    fi
  done

  # syslinux
  for f in "$PROFILE_DIR"/syslinux/archiso_sys*.cfg; do
    [[ -f "$f" ]] || continue
    if grep -q 'archisobasedir=' "$f" && ! grep -q 'console=ttyS0' "$f"; then
      sed -i "s|\(APPEND .*archisobasedir=[^ ]*\)|\1 $add|" "$f"
    fi
  done

  # grub (present in some base profiles)
  f="$PROFILE_DIR/grub/grub.cfg"
  if [[ -f "$f" ]] && ! grep -q 'console=ttyS0' "$f"; then
    sed -i "s|\(linux .*/vmlinuz-linux\)|\1 $add|" "$f"
  fi

  ok "serial console wired into boot entries"
}
