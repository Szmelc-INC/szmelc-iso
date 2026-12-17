# Testing an ISO

> Headless QEMU boot checks, UEFI, and interactive runs.

```sh
szmelc-iso test                 # newest ISO in out/, BIOS
szmelc-iso test --uefi          # via OVMF firmware (edk2-ovmf)
szmelc-iso test --timeout 600   # slow host / no KVM
szmelc-iso test --iso other.iso
szmelc-iso build --test         # build, then test
```

The test boots the ISO with no display and a serial console, and passes when
a login prompt (or root shell) appears. On failure the last 40 serial lines
are printed and the full log is kept at `out/last-test-serial.log`.

szmelc-iso adds `console=ttyS0,115200` to the ISO's boot entries so this works
— it also means you can watch the boot of a real machine over serial.

## Knobs

| Variable | Default | Meaning |
|----------|---------|---------|
| `QEMU_MEM` | `4G` (or settings `qemu_memory`) | guest RAM |
| `QEMU_SMP` | `4` | guest CPUs |
| `QEMU_TIMEOUT` | `300` | seconds to wait for the prompt |
| `UEFI` | `0` | `1` = boot via OVMF |

## Interactive

```sh
qemu-system-x86_64 -enable-kvm -m 4G -smp 4 -cdrom out/*.iso
# UEFI:
qemu-system-x86_64 -enable-kvm -m 4G \
  -drive if=pflash,format=raw,readonly=on,file=/usr/share/edk2/x64/OVMF_CODE.4m.fd \
  -cdrom out/*.iso
```

## When it does not boot

- `!` no KVM → set `QEMU_TIMEOUT=900`, or join the `kvm` group.
- BIOS works, UEFI does not → check `os.bootmodes` contains a `uefi.*` mode.
- stuck at "Waiting for device" → the ISO label changed after a partial
  build; run `szmelc-iso clean && szmelc-iso build`.
