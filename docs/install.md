# Installation

> The package, building from source, and what the host needs.

```sh
git clone https://github.com/Szmelc-INC/szmelc-iso
cd szmelc-iso/packaging/arch && makepkg -si      # Arch
nix run github:Szmelc-INC/szmelc-iso             # Nix
make install PREFIX=~/.local                     # anywhere with Go
```

`sziso` is a short name for the same program.

## Host requirements

Builds are rootless. They need unprivileged user namespaces and a range of
subordinate ids for your user; `szmelc-iso doctor` checks both and prints the
command that fixes what is missing.

Each distribution needs its own tools on the host. `szmelc-iso plan` lists
exactly the ones your config uses. On Arch they are all in the official
repositories:

| To build | Packages |
|----------|----------|
| Arch | `archiso` |
| NixOS | `nix` (no daemon and no `/nix` needed) |
| Alpine | `apk-tools distribution-gpg-keys` |
| Fedora, RHEL family, openSUSE | `dnf distribution-gpg-keys` |
| Debian, Ubuntu | `debootstrap debian-archive-keyring ubuntu-keyring` |
| Void | nothing extra |
| any ISO or disk except native Arch and NixOS | `limine busybox libisoburn squashfs-tools mtools dosfstools` |
| boot tests | `qemu-base edk2-ovmf` |
| other architectures | `qemu-user-static qemu-user-static-binfmt` |

If tools are missing and `podman` is installed, the same build runs in a
container that has them. `build.executor` forces either way.
