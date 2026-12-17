# Recipes

> Copy-paste solutions for common customisations.

## Add a user with sudo

`hooks/customize.sh` (runs in the chroot):

```sh
useradd -m -G wheel -s /bin/bash live
echo 'live:live' | chpasswd
echo '%wheel ALL=(ALL:ALL) ALL' > /etc/sudoers.d/10-wheel
chmod 0440 /etc/sudoers.d/10-wheel
```

## Enable services

```sh
szmelc-iso config set hooks.customize_airootfs 'systemctl enable NetworkManager sshd'
```

or for something that must happen on the running system:

```sh
szmelc-iso config set hooks.on_first_boot 'systemctl enable --now bluetooth'
```

## Ship dotfiles to every user

```sh
cp ~/.zshrc overlay/etc/skel/.zshrc
szmelc-iso config add files 'src=etc/skel/.zshrc dst=/etc/skel/.zshrc mode=0644'
szmelc-iso config add pacman.packages zsh
```

## A script on PATH

```sh
install -Dm755 mytool overlay/usr/local/bin/mytool
szmelc-iso config add files 'src=usr/local/bin/mytool mode=0755'
```

## Your own repository

```sh
szmelc-iso config add pacman.repos 'myrepo=https://repo.example.com/$arch'
szmelc-iso config add pacman.packages my-package
```

## An AUR package

```sh
git clone https://aur.archlinux.org/yay-bin.git pkgbuilds/yay-bin
szmelc-iso config add pacman.local_packages yay-bin
```

## Two editions from one base

```
config.d/            (base: os, packages, files)
editions/desktop/    -> 10-base.toml (symlink) + 50-desktop.toml
editions/server/     -> 10-base.toml (symlink) + 50-server.toml
```

```sh
szmelc-iso -c editions/desktop build
szmelc-iso -c editions/server  build
```

See `docs merge` for how arrays append and `"key!"` replaces.

## Lift files out of another ISO

```sh
mkdir /tmp/iso && bsdtar -xf other.iso -C /tmp/iso arch/x86_64/airootfs.sfs
szmelc-iso fold /tmp/iso/arch/x86_64/airootfs.sfs etc/xdg   # -> overlay/etc/xdg
```

Then map the files you want with `config add files`.

## Pack / unpack squashfs

```sh
szmelc-iso squash ./rootfs out/rootfs.sfs
szmelc-iso unsquash out/rootfs.sfs /tmp/rootfs
```

## Build in CI

```sh
szmelc-iso doctor --json > doctor.json || true
szmelc-iso validate --json > findings.json
szmelc-iso build --test
```

Containers need user namespaces and sub-IDs for rootless builds
(`docs install`).
