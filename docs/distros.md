# Distributions

> What can be built, how, and how well it is tested.

`szmelc-iso distros` prints the catalog. Set the base with `build.distro`,
the release with `build.release`.

| id | installed with | image built by | boot-tested |
|----|----------------|----------------|-------------|
| `arch` | pacman | mkarchiso (native) | BIOS, UEFI |
| `nixos` | nix | isoImage (native) | BIOS, UEFI |
| `alpine` | apk | universal | BIOS, UEFI; aarch64 UEFI; ISO, disk, OCI |
| `fedora` | dnf | universal | BIOS, UEFI |
| `almalinux` | dnf | universal | BIOS, UEFI |
| `rocky` | dnf | universal | BIOS, UEFI |
| `centos` | dnf | universal | no |
| `debian` | debootstrap, apt | universal | BIOS, UEFI |
| `ubuntu` | debootstrap, apt, snap | universal | BIOS, UEFI, with a seeded snap |
| `opensuse` | dnf, then zypper | universal | BIOS, UEFI |
| `void` | xbps | universal | BIOS, UEFI |

"Boot-tested" means: built on an Arch host, booted in QEMU, and seen to reach
a login prompt with the first-boot hook reporting success. "no" means the
plan is generated and checked, but nobody has booted the result yet.

## Two ways to build

- **native**: the distribution's own image tool. mkarchiso for Arch, the
  `isoImage` module for NixOS. ISO output only.
- **universal**: szmelc-iso installs a root filesystem with the distribution's
  package manager, then adds its own live initramfs and the Limine boot
  loader. Works for every distribution, output and hybrid.

`build.builder = "auto"` uses native when it can do what the config asks.

## Architectures

`os.arch` selects the target. Foreign architectures are installed through
qemu-user, so they are slower. Which ones exist depends on the distribution;
the validator tells you.

## Notes

- Fedora, the RHEL family and openSUSE images boot with `selinux=0`.
- openSUSE is bootstrapped with dnf from openSUSE's repositories and keys; the
  finished system uses zypper.
- Red Hat Enterprise Linux itself needs a subscription. Use AlmaLinux or
  Rocky, or point `[distros.<id>]` at your own mirror.
