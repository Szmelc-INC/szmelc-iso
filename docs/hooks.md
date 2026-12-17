# Hooks

> Run your own shell at three stages of the build.

```toml
[hooks]
customize_airootfs = "hooks/customize.sh"   # a file, relative to the project
on_build = '''
  echo "building $OS_NAME for $OS_ARCH"
'''
on_first_boot = '''
  systemctl enable --now sshd
'''
```

A value is either an inline script (use TOML's `'''…'''` — no escaping
needed) or a path to a `.sh` file.

## Stages

| Hook | When | Where | Typical use |
|------|------|-------|-------------|
| `on_build` | after the profile is assembled, before mkarchiso | build host; `$TARGET` = profile's `airootfs/` | generate files into the rootfs, fetch assets |
| `customize_airootfs` | during mkarchiso | inside the new rootfs (chroot, root) | locale, users, `systemctl enable`, tweaks |
| `on_first_boot` | first boot of the live ISO | the live system, oneshot unit | anything that needs the running system |

## Environment

Every hook gets the config as variables:

| Variable | From |
|----------|------|
| `$OS_NAME`, `$OS_LABEL`, `$OS_EDITION`, `$OS_ARCH` | `[os]` |
| `$TARGET` | rootfs path (`/` inside the chroot) |

Hooks run with `set -euo pipefail`: the first failing command stops the
build, and the error is shown with the hook's name.

## Edit from the shell or TUI

```sh
szmelc-iso config set hooks.on_build "$(cat my-build-step.sh)"
szmelc-iso config edit hooks.on_build      # open $EDITOR at the hook
```

In the TUI, `Enter` on a hook opens it in your editor; for file hooks it opens
the script itself.

## Notes

- archiso marks `customize_airootfs.sh` as deprecated but still runs it; you
  will see a warning in the build log. It is the simplest way to customise the
  rootfs, so szmelc-iso keeps supporting it.
- The validator flags hooks that write to host paths like `/etc` or `/usr`
  outside `$TARGET` (yellow), since `on_build` runs on your machine.
