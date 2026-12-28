# Testing

> Prove that an image boots.

```sh
szmelc-iso build --test         # build, then boot
szmelc-iso test                 # newest image in out/, BIOS
szmelc-iso test --uefi
szmelc-iso test other.iso --expect 'Welcome to'
szmelc-iso run                  # in a window, to use it
```

`test` boots the image headless in QEMU and reads its serial console. It
passes when a login prompt appears and, if the config has an `on_first_boot`
hook, when that hook reports success. That makes the hook a good place for your
own checks:

```toml
[hooks]
on_first_boot = "systemctl is-active sshd && htop --version"
```

Images are opened read-only or as a snapshot, so testing never changes them.
The serial log is kept next to the image.

| Flag | Meaning |
|------|---------|
| `--uefi` | UEFI firmware (always used for other architectures) |
| `--timeout N` | seconds to wait, default 300 |
| `--memory 4G` | guest memory, default 2G or `qemu_memory` in the settings |
| `--arch aarch64` | for an image given by path |
| `--no-network` | no network card |
| `--expect RE` | a pattern that must appear; repeatable; replaces the defaults |

Without `/dev/kvm`, and for foreign architectures, the guest is emulated:
allow several minutes.
