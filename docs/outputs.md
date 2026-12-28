# Outputs

> ISO, disk image, container, tarball: from one config, in one build.

```toml
[build]
outputs     = ["iso", "disk", "oci"]
compression = "zstd"      # zstd, xz, lz4, gzip
disk_size   = "16G"       # for disk
```

| Output | File | What it is |
|--------|------|------------|
| `iso` | `.iso` | hybrid live medium for USB, DVD and VMs; BIOS and UEFI; changes live in RAM |
| `disk` | `.img` | GPT disk with an EFI partition and an ext4 root; boots on BIOS and UEFI and keeps changes |
| `oci` | `.oci.tar` | container image: `podman load -i FILE` |
| `tar` | `.rootfs.tar.zst` | the root filesystem, with owners, xattrs and ACLs |
| `squashfs` | `.rootfs.squashfs` | the same as squashfs |

`oci`, `tar` and `squashfs` alone need no kernel, so none is installed.

## The live ISO

The boot menu offers a normal start, a start that copies the image to RAM (the
medium can then be removed), and a rescue shell inside the initramfs. Add
kernel arguments with `live.cmdline`.

## The disk image

Copy it to a disk with any raw-image tool, or boot it in a VM. The kernel and
initramfs are on the EFI partition and are written at build time: a kernel
update inside the system does not change them by itself.
