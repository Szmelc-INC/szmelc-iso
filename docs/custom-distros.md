# Custom distributions

> Any package manager, described in the config.

```toml
[build]
distro = "mylinux"

[distros.mylinux]
tools     = ["curl", "tar"]             # programs the host must have
mirror    = "https://example.org/mylinux"
release   = "stable"
init      = "systemd"                   # systemd, openrc, runit, sysvinit
packages  = ["base"]                    # always installed
kernel    = ["linux"]                   # added for bootable outputs
bootstrap = '''
curl -fsSL "$MIRROR/rootfs-$ARCH.tar.xz" | tar -xJ -C "$ROOT"
'''
install = '''
mypkg install $PACKAGES
'''
```

`bootstrap` runs on the host as root of a private namespace and must fill
`$ROOT`. `install` is optional and runs inside the new root, with `/proc`,
`/sys`, `/dev` and DNS ready.

| Variable | Meaning |
|----------|---------|
| `$ROOT` | the directory to fill |
| `$PACKAGES` | `packages` + `software.packages` + the kernel if needed |
| `$ARCH`, `$RELEASE`, `$MIRROR` | from the config |
| `$STAGE` | scratch directory |
| `$CACHE` | kept between builds |
| `$PROJECT` | the project directory |

If the package manager itself needs a working root while it runs from outside,
call `prepare_root "$ROOT"` first: it mounts `/dev`, `/proc`, `/sys` and `/run`
there until the step ends.

You are responsible for checking signatures of what `bootstrap` downloads.
`examples/custom` builds Void Linux with musl this way.
