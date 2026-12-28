#!/usr/bin/env bash
# customize_airootfs hook — runs INSIDE the chroot as root during the build.
# $TARGET is "/" here (the chroot root); config env ($OS_NAME, ...) is exported
# by the toolkit before this body runs.
set -euo pipefail

# Locale / clock — the bare minimum for a sane live environment.
sed -i 's/^#\(en_US.UTF-8 UTF-8\)/\1/' /etc/locale.gen || true
locale-gen || true
echo "LANG=en_US.UTF-8" > /etc/locale.conf
ln -sf /usr/share/zoneinfo/UTC /etc/localtime

# Brand the login banner from config.
printf '\n  %s (%s) — live medium\n\n' "${OS_NAME:-SzmelcOS}" "${OS_EDITION:-base}" > /etc/motd

# NetworkManager on by default; on_first_boot re-asserts it on the live system.
systemctl enable NetworkManager.service || true
