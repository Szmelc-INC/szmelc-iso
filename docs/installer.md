# Installing to disk

> szmelcinstall: from the live system to a permanent one, on any distribution.

```toml
[live]
installer = true
```

ships `szmelcinstall` in the image. Boot the medium and run it as root. It asks
for the disk, an administrator and a hostname, then copies the running system,
including changes you made since boot.

Unattended:

```sh
printf '%s\n' "$PASSWORD" | szmelcinstall --disk /dev/vda --yes \
  --user me --password-stdin --hostname box --timezone Europe/Warsaw
szmelcinstall --disk /dev/vda --dry-run
```

**The whole disk is erased.** Without `--yes` you must type the disk's name to
confirm. The medium itself and disks in use are refused.

## What it creates

- GPT with a BIOS boot area, a 512 MiB EFI partition and an ext4 root; the
  result boots on BIOS and UEFI
- a new machine id, SSH host keys on the next start of sshd, a new `fstab`
- with `--user`: an administrator in `wheel` or `sudo`, and a locked root

The `on_first_boot` hook runs once more on the installed system.

## Limits

- There is no dual boot, encryption or custom partitioning. Use the
  distribution's own installer for those.
- The kernel on the EFI partition is the one from the medium. Kernel updates
  do not replace it by themselves (`docs outputs`).
- Snapshots can carry it too: `szmelc-iso snapshot --installer`.
- On Arch it selects the universal builder instead of mkarchiso. NixOS has
  `nixos-install`.
