# Validation

> Red stops the build. Yellow means look again.

```sh
szmelc-iso validate          # exit 1 if anything is red
szmelc-iso validate --json
```

The TUI shows the same findings on its first tab and marks the rows they
concern; `n` jumps from one to the next.

## Red

- invalid TOML, a wrong type, an unknown key
- `os.name` or `os.arch` missing
- unknown distribution, or no port for that architecture
- a value outside its list (`build.outputs`, `sig`, layer modes, …)
- `[pacman]` used with a distribution that is not Arch
- label over 11 characters, unknown boot mode
- `[[files]]`: missing source, relative destination, non-octal mode
- `pacman.local_packages` without a PKGBUILD
- a hook that names a missing file
- a repository without a server, or with an unusable name

## Yellow

- no packages named
- a package the host's pacman databases do not know (Arch without extra repositories)
- a repository without HTTPS or without mandatory signatures
- no UEFI boot mode, or a deprecated boot mode name
- an `on_build` hook that seems to write to the host
- a very large overlay file, a hook name that is never run

`szmelc-iso config keys <key>` explains a key and its allowed values.
