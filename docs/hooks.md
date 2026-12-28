# Hooks

> Your own shell at three points of the build.

```toml
[hooks]
customize_airootfs = "hooks/customize.sh"   # a file, relative to the project
on_build = '''
  cp "$PROJECT/version.txt" "$TARGET/etc/my-version"
'''
on_first_boot = '''
  systemctl enable --now sshd
'''
```

A value is an inline script or the path of a `.sh` file.

| Hook | Runs | `$TARGET` |
|------|------|-----------|
| `customize_airootfs` | inside the new root, as root, after packages and files | `/` |
| `on_build` | on the host, just before the image is packed | the root being built (Arch: the profile's `airootfs/`; NixOS: the directory of `configuration.nix`) |
| `on_first_boot` | once, in the booted system | `/` |

Hooks also get `$OS_NAME`, `$OS_LABEL`, `$OS_EDITION`, `$OS_ARCH`,
`$OS_VERSION` and `$OS_DISTRO`. The first failing command stops the build.

`on_first_boot` reports on every console, and `szmelc-iso test` fails if the
hook did not succeed. On a live ISO every boot is a first boot.

Only Arch and `bash` shebangs guarantee bash inside the image; elsewhere hooks
run with `/bin/sh`.

On NixOS `customize_airootfs` becomes an activation script. Prefer a module:
`nix.modules = ["nix/desktop.nix"]`.
