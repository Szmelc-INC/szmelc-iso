# Config reference

> Every key in szmelc.toml: type, meaning, defaults, valid values.

The config is TOML. Only the keys below are accepted — anything else is a red
validation finding, so typos never pass silently. `szmelc-iso config keys`
prints this list from the program itself; `szmelc-iso config keys <key>`
shows one key in detail.

## [os]

| Key | Type | Required | Meaning |
|-----|------|----------|---------|
| `name` | string | yes | Distro name. Lower-cased into the ISO file name; `$OS_NAME` in hooks. |
| `label` | string | | ISO volume label, **max 11 chars** (A–Z, 0–9, `_`). Default: upper-cased name. |
| `edition` | string | | Free tag (base, desktop…). `$OS_EDITION` in hooks. |
| `arch` | enum | yes | `x86_64` (the only arch releng builds). |
| `bootmodes` | list | | How it boots. See below. |

### Boot modes

| Mode | Firmware | Notes |
|------|----------|-------|
| `bios.syslinux` | legacy BIOS | adds the `syslinux` package automatically |
| `uefi.systemd-boot` | UEFI | releng's default |
| `uefi.grub` | UEFI | adds `grub`; use for Secure-Boot shim setups |

Default: `["bios.syslinux", "uefi.systemd-boot"]`. Old dotted names
(`bios.syslinux.mbr`, `uefi-x64.systemd-boot.esp`, …) still work in archiso
but are deprecated; the validator flags them yellow and tells you the new
name.

## [pacman]

| Key | Type | Meaning |
|-----|------|---------|
| `packages` | list | Packages installed into the live system. |
| `local_packages` | list | Packages built from `pkgbuilds/<name>/PKGBUILD` (see `docs local-packages`). |
| `repos` | list of `{name, server}` | Extra repositories, appended to the build's `pacman.conf`. |

`mkinitcpio`, `mkinitcpio-archiso` and the boot loader packages for your
boot modes are always added — you cannot forget them.

```toml
[pacman]
repos = [
  { name = "myrepo", server = "https://repo.example.com/$arch" },
]
packages = ["base", "linux", "linux-firmware", "networkmanager"]
local_packages = ["my-welcome"]
```

## [[files]]

One block per file copied from `overlay/` into the ISO. See `docs files`.

```toml
[[files]]
src  = "usr/local/bin/hello"   # relative to overlay/
dst  = "/usr/local/bin/hello"  # absolute, on the ISO
mode = "0755"                  # octal
```

## [hooks]

Shell run at build stages: inline (`'''…'''`) or a path to a `.sh` file
(relative to the project). See `docs hooks`.

| Hook | Runs | Where |
|------|------|-------|
| `customize_airootfs` | during mkarchiso | inside the new rootfs (chroot, as root) |
| `on_build` | before mkarchiso | on the build host; `$TARGET` = profile's airootfs/ |
| `on_first_boot` | first boot of the live system | as a oneshot systemd unit |

## Editing

From the shell (comments and formatting are preserved):

```sh
szmelc-iso config set os.name "My Distro"
szmelc-iso config set os.bootmodes bios.syslinux,uefi.systemd-boot
szmelc-iso config add pacman.packages htop
szmelc-iso config rm pacman.packages nano
szmelc-iso config unset os.edition
```

Lists accept `a,b,c`, `a b c`, or a TOML array `["a", "b"]`.

## No secrets

Never put passwords, keys or tokens in the config — it is meant to be
committed. Reference them by path from a hook, or read them from the
environment at build time.
