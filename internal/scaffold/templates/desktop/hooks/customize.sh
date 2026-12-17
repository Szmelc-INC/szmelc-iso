#!/usr/bin/env bash
# customize_airootfs hook — runs INSIDE the new rootfs (chroot) as root.
# Config values are exported: $OS_NAME, $OS_EDITION, $OS_LABEL, $OS_ARCH.
set -euo pipefail

sed -i 's/^#\(en_US.UTF-8 UTF-8\)/\1/' /etc/locale.gen || true
locale-gen || true
echo "LANG=en_US.UTF-8" > /etc/locale.conf
ln -sf /usr/share/zoneinfo/UTC /etc/localtime

# A desktop live user (password: live) with sudo.
id live >/dev/null 2>&1 || useradd -m -G wheel -s /bin/bash live
echo 'live:live' | chpasswd
echo '%wheel ALL=(ALL:ALL) ALL' > /etc/sudoers.d/10-wheel
chmod 0440 /etc/sudoers.d/10-wheel

systemctl enable NetworkManager.service lightdm.service || true
systemctl set-default graphical.target || true
