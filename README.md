<p align="center"><img src="packaging/icons/szmelc-iso.svg" width="96" alt=""></p>

# szmelc-iso

One readable config, any Linux: bootable ISO, disk image, container or root
tarball. Without root.

![release](https://img.shields.io/github/v/tag/Szmelc-INC/szmelc-iso?label=release)
![license](https://img.shields.io/badge/license-MIT-105c5c)

```sh
szmelc-iso init my-os --distro alpine && cd my-os
szmelc-iso build --test      # build it, then watch it boot in QEMU
```

Or run `szmelc-iso` for the TUI.

## What it does

- **Any distribution, natively.** Arch through mkarchiso and pacman by default;
  NixOS, Alpine, Fedora, AlmaLinux, Rocky, CentOS Stream, Debian, Ubuntu,
  openSUSE and Void through their own package managers and signed repositories.
  If the tools are missing, the same build runs in podman.
- **Hybrids.** Debian on Arch's kernel, with a complete Alpine and Fedora
  inside whose commands you can call.
- **Snapshots.** Turn an installed system into an image: shareable, with
  accounts and secrets removed, or a full personal clone.
- **Install to disk.** `szmelcinstall` puts any live image, snapshots included,
  onto a disk.
- **Every output from one build.** ISO (BIOS and UEFI), raw disk, OCI
  container, tarball, squashfs. x86_64, and other architectures through qemu.
- **Proof.** `test` boots the image and passes only when it reaches a login
  prompt and your first-boot checks succeed.
- **No surprises.** `plan` shows every step and command first, or writes the
  whole build as one bash script.

## A mutant in 20 lines

```toml
[os]
name = "Mutant"
arch = "x86_64"

[build]
distro = "debian"

[[layers]]
name   = "archkernel"
distro = "arch"
mode   = "kernel"

[[layers]]
name     = "alpine"
distro   = "alpine"
mode     = "strata"
packages = ["figlet"]
expose   = ["apk", "figlet"]
```

## Install

```sh
git clone https://github.com/Szmelc-INC/szmelc-iso
cd szmelc-iso/packaging/arch && makepkg -si     # Arch
nix run github:Szmelc-INC/szmelc-iso            # Nix
make install PREFIX=~/.local                    # anywhere with Go
```

`szmelc-iso doctor` says what your machine can build and how to get the rest.

## Tested

Every distribution above was built on Arch and booted in QEMU on BIOS and UEFI,
with the first-boot hook reporting success; so were Alpine on aarch64, Ubuntu
with a seeded snap, the hybrid, snapshots in both modes, and installations to
disk from a USB medium. Details: [docs/distros.md](docs/distros.md).

## Documentation

The manual is in [docs/](docs/index.md), in the TUI, and in
`szmelc-iso docs`. Start with the [quick start](docs/quickstart.md), then
[distributions](docs/distros.md), [hybrids](docs/hybrids.md),
[snapshots](docs/snapshot.md) and the [config reference](docs/config.md).
Working configs are in [examples/](examples).

## Development

```sh
make check      # what a pull request must pass
```

[DESIGN.md](DESIGN.md) explains the architecture. MIT licensed.
