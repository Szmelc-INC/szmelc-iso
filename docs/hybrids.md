# Hybrids

> Graft other distributions onto the base system.

Each `[[layers]]` entry is a complete second system, installed by its own
package manager from its own signed repositories.

```toml
[build]
distro = "debian"             # what you log in to

[[layers]]
name   = "archkernel"
distro = "arch"
mode   = "kernel"             # the image boots Arch's kernel

[[layers]]
name     = "alpine"
distro   = "alpine"
mode     = "strata"           # all of Alpine in /strata/alpine
packages = ["figlet"]
expose   = ["apk", "figlet"]  # callable from the base
```

`szmelc-iso init mutant --template hybrid` starts from this.

## Modes

**kernel** replaces the base's kernel modules and firmware with the layer's and
boots its kernel. One layer at most.

**strata** keeps the system whole in `/strata/<name>`. Nothing is mixed, so
musl and glibc, or two package databases, cannot get in each other's way.
`expose` creates wrappers in `/usr/local/bin`. Any other command:

```sh
strata alpine apk add vim
```

Strata share the base's devices, `/home`, `/tmp` and network. Root enters them
directly; other users need `bubblewrap` in the base.

**merge** copies `paths` into the base.

```toml
[[layers]]
name     = "tools"
distro   = "fedora"
mode     = "merge"
packages = ["foo"]
paths    = ["/opt/foo"]
conflict = "fail"             # or keep, replace
```

Merged programs run against the base's libraries. That works for static
binaries, scripts, data and self-contained trees; for anything else use strata.
`conflict = "fail"` stops the build and lists files both systems have.

NixOS cannot be a layer or have layers, because its root is not a normal
directory tree.
