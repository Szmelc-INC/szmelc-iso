# Config reference

> Every key of szmelc.toml. The same text: `szmelc-iso config keys <key>`.

Unknown keys are errors, so typos never pass silently. A config is one
`szmelc.toml` or a `config.d/` directory (`docs merge`).

```sh
szmelc-iso config set os.name "My OS"
szmelc-iso config add software.packages htop btop
szmelc-iso config rm software.packages btop
szmelc-iso config unset live.user
```

Edits keep comments and layout, and are undone if the result would be invalid.
Never put passwords or tokens in the config: it is meant to be committed.

## [os]

| Key | Type | Meaning |
|-----|------|---------|
| `os.arch` | enum | **Required.** Target CPU architecture. Which ones exist depends on the distro (szmelc-iso distros). Foreign architectures are built through qemu-user binfmt handlers. One of: `x86_64`, `aarch64`, `riscv64`, `loongarch64`, `i686`, `armv7`. |
| `os.bootmodes` | multi | How the ISO boots. bios.syslinux = legacy BIOS; uefi.systemd-boot = UEFI (default for releng); uefi.grub = UEFI via GRUB (also supports Secure-Boot shims). Pick at least one BIOS and one UEFI mode for widest compatibility. Any of: `bios.syslinux`, `uefi.systemd-boot`, `uefi.grub`. |
| `os.edition` | string | Free-form edition tag (base, desktop, server…). Exported to hooks as $OS_EDITION. |
| `os.hostname` | string | Host name of the live system. Default: derived from the name. |
| `os.label` | string | Filesystem label of the ISO (iso_label). At most 11 characters; upper-case A-Z, 0-9 and _ are safest. Defaults to the upper-cased name. |
| `os.name` | string | **Required.** Human-readable distribution name. Used in the ISO file name (lower-cased) and exported to hooks as $OS_NAME. |
| `os.version` | string | Version in the image file name. Default: today's date. |

## [build]

| Key | Type | Meaning |
|-----|------|---------|
| `build.builder` | enum | native = the distribution's own image tool (mkarchiso, NixOS isoImage); universal = szmelc-iso's live initramfs and Limine, for every distro and output; auto picks native when it can do what the config asks. One of: `auto`, `native`, `universal`. |
| `build.compression` | enum | Root image compression: zstd (fast, default), xz (smallest), lz4 (fastest boot), gzip. One of: `zstd`, `xz`, `gzip`, `lz4`. |
| `build.disk_size` | string | Size of the disk output, e.g. 8G (default). |
| `build.distro` | enum | The system the image is built from, installed with its own package manager on this host. Default: arch. Your own definitions in [distros.<id>] are accepted too. One of: `arch`, `nixos`, `alpine`, `fedora`, `almalinux`, `rocky`, `centos`, `debian`, `ubuntu`, `opensuse`, `void`. |
| `build.executor` | enum | host = with this machine's own tools; podman = the same steps in a container that has them; auto = the host, and podman only when tools are missing. One of: `auto`, `host`, `podman`. |
| `build.mirror` | string | Package mirror to use instead of the distribution's default. |
| `build.outputs` | multi | What to produce: iso (live medium), disk (raw image that boots and persists), tar and squashfs (root filesystem), oci (container image). Any of: `iso`, `disk`, `oci`, `tar`, `squashfs`. |
| `build.release` | string | Distribution release, e.g. trixie, 45, latest-stable. Default: the current one (szmelc-iso distros). |

## [software]

| Key | Type | Meaning |
|-----|------|---------|
| `software.exclude` | list | Packages to leave out, even when they are part of the default set. |
| `software.flatpaks` | list | Flathub applications installed system-wide. Needs flatpak in software.packages. |
| `software.packages` | list | Packages by the distribution's own names; for NixOS, nixpkgs attributes. On Arch this is the same list as pacman.packages. |
| `software.repos` | repos | Additional repositories in the distribution's own format. key = path to the signing key; suite and components are for APT. Unsigned repositories need sig = "never". |
| `software.services` | list | Services enabled at boot (systemd units, OpenRC or runit services; NixOS: services.<name>.enable). |
| `software.snaps` | list | Snaps seeded into the image, installed by snapd on first boot. Needs an APT-based distro. |

## [pacman]

| Key | Type | Meaning |
|-----|------|---------|
| `pacman.local_packages` | list | Packages built from ./pkgbuilds/<name>/PKGBUILD with makepkg, served from a local repo during the build and installed like any other package. |
| `pacman.packages` | list | Packages from the configured repos installed into the live system (packages.x86_64). In a config.d/ setup the lists of every file are appended; name the key "packages!" to replace instead. |
| `pacman.repos` | repos | Additional pacman repositories, written into the build-time pacman.conf after the stock ones. Use https:// servers; $arch and $repo are expanded by pacman. |

## [live]

| Key | Type | Meaning |
|-----|------|---------|
| `live.autologin` | bool | Log the live user (or root) in on tty1. systemd distributions and NixOS. |
| `live.cmdline` | list | Extra kernel command line arguments. |
| `live.installer` | bool | Ship szmelcinstall, which installs the running live system onto a disk, on any distribution. Uses the universal builder; for NixOS use nixos-install. |
| `live.user` | string | Create this passwordless user with sudo/wheel rights on the live system. |

## [nix]

| Key | Type | Meaning |
|-----|------|---------|
| `nix.modules` | list | NixOS module files (relative to the project) merged into the generated configuration. |

## [layers]

| Key | Type | Meaning |
|-----|------|---------|
| `layers` | layers | Other distributions grafted onto the base. mode = kernel boots their kernel; strata puts the whole system in /strata/<name> and exposes chosen commands; merge copies chosen paths. |
| `layers[].conflict` | enum | merge mode: what to do with files that exist in both systems. One of: `keep`, `replace`, `fail`. |
| `layers[].distro` | enum | Any distribution from `szmelc-iso distros`. One of: `arch`, `nixos`, `alpine`, `fedora`, `almalinux`, `rocky`, `centos`, `debian`, `ubuntu`, `opensuse`, `void`. |
| `layers[].expose` | list | strata mode: commands callable from the base system. |
| `layers[].mirror` | string | Package mirror for this layer. |
| `layers[].mode` | enum | kernel, merge or strata. One of: `kernel`, `merge`, `strata`. |
| `layers[].name` | string | Lower-case letters, digits and dashes. |
| `layers[].packages` | list | Packages installed into this layer. |
| `layers[].paths` | list | merge mode: absolute paths copied into the base. |
| `layers[].release` | string | Release of this layer's distribution. |
| `layers[].repos` | repos | Extra repositories for this layer. |

## [files]

| Key | Type | Meaning |
|-----|------|---------|
| `files` | files | Host → ISO file mapping. src is a file or directory below ./overlay/, dst the absolute path inside the image, mode the octal permission of a file (directories keep their own modes). |
| `files[].dst` | string | Absolute path inside the live system. |
| `files[].mode` | string | Octal permission, e.g. 0644 or 0755. |
| `files[].src` | string | Path relative to ./overlay/ on the build host. |

## [hooks]

| Key | Type | Meaning |
|-----|------|---------|
| `hooks` | hooktable | Shell run at build stages. Each value is an inline script ('''…''') or a path to a .sh file (relative to the project). customize_airootfs runs inside the new root; on_build runs on the host just before the image is assembled ($TARGET = the root being built); on_first_boot runs once in the booted system. |
| `hooks.customize_airootfs` | text | Runs inside the new rootfs (chroot) during mkarchiso. archiso marks customize_airootfs.sh as deprecated but still runs it. |
| `hooks.on_build` | text | Runs on the build host after the profile is assembled and before mkarchiso. $TARGET points at the profile's airootfs/; config values are exported as $OS_NAME, $OS_LABEL, … |
| `hooks.on_first_boot` | text | Runs once on the live system's first boot via a oneshot systemd unit. |

## [distros]

| Key | Type | Meaning |
|-----|------|---------|
| `distros` | open | [distros.<id>] teaches szmelc-iso a system it does not know: a bootstrap script that fills $ROOT, an optional in-chroot install script, init, kernel and tools. |
