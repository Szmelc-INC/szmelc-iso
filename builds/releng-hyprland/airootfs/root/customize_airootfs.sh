#!/bin/bash
set -euxo pipefail
echo "AIROOTFS CUSTOM SCRIPT..."

# ZSH n shit
cp -a /szmelc/skel/. /etc/skel/

# Szmelc Repo
# cat > /tmp/szmelc-aur.conf <<EOF
# [szmelc]
# SigLevel = Optional TrustAll
# Server = https://packages.szmelc.com/x86_64
# EOF
# cat /tmp/szmelc-aur.conf >> /etc/pacman.conf
# rm /tmp/szmelc-aur.conf

pacman -Syy

# === Yay ===
#git clone https://aur.archlinux.org/yay.git /tmp/yay
#makepkg -si /tmp/yay/PKGBUILD && rm -rf /tmp/yay

# ACCOUNTS
echo "root:root" | chpasswd
useradd -m -G wheel -s /bin/zsh entropy || true
passwd -d entropy || true
echo '%wheel ALL=(ALL:ALL) NOPASSWD: ALL' >/etc/sudoers.d/00-wheel-nopasswd
chmod 0440 /etc/sudoers.d/00-wheel-nopasswd

# BRANDING
echo "Customizing Brand"
echo "entropy" > /etc/hostname
echo "Entropy Linux [Bv1] [Releng]" > /etc/entropy-release
echo "Welcome to Entropy Linux" > /etc/issue

# Patching os-release
cat > /etc/os-release <<EOF
NAME="Entropy Linux"
PRETTY_NAME="Entropy Linux"
ID=entropy
BUILD_ID=rolling
ANSI_COLOR="38;2;9;110;88"
HOME_URL="https://szmelc.com/"
LOGO=entropy
EOF

echo "Step 2"

# Shell
chsh -s /bin/zsh root
sed -i 's|^SHELL=.*|SHELL=/bin/zsh|' /etc/default/useradd

# Network
systemctl enable NetworkManager
systemctl enable sshd
systemctl enable seatd

sleep 1
figlet "COMPLETE"

# Unmount /proc
umount -l /proc || true

sleep 1
