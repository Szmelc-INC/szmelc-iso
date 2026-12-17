# SzmelcISO manual

> One TOML config → one command → a bootable, repeatable Arch Linux live ISO.

szmelc-iso is a thin, honest layer over Arch's own `mkarchiso`. You describe
your distro in `szmelc.toml` (name, packages, files, hooks); szmelc-iso turns
that into an archiso profile, builds local packages, runs your hooks and calls
`mkarchiso` — **rootless**, no sudo.

## Where to start

| You want to…                         | Read                                    |
|--------------------------------------|-----------------------------------------|
| build your first ISO in 5 minutes    | `szmelc-iso docs quickstart`            |
| install szmelc-iso / check the host  | `szmelc-iso docs install`               |
| drive everything from the keyboard   | `szmelc-iso docs tui`                   |
| script it                            | `szmelc-iso docs cli`                   |
| know every config key                | `szmelc-iso docs config`                |
| split a config into many files       | `szmelc-iso docs merge`                 |
| ship your own files / packages       | `files`, `local-packages`               |
| run code during the build            | `szmelc-iso docs hooks`                 |
| fix a failed build                   | `szmelc-iso docs troubleshooting`       |
| copy a working example               | `szmelc-iso docs recipes`               |

## The three directories

- **toolkit** — szmelc-iso's own Makefile and `lib/*.sh`
  (`/usr/share/szmelc-iso` when installed). You never edit it.
- **project** — your distro: `szmelc.toml`, `overlay/`, `pkgbuilds/`,
  `hooks/`, and the build outputs `work/` and `out/`.
- **config** — `szmelc.toml`, or a `config.d/` directory of TOML files that
  are merged together.

`szmelc-iso config path` prints all three.

## The loop

```sh
szmelc-iso init my-distro && cd my-distro
szmelc-iso                 # TUI: edit, validate, build, test, read docs
# or, scripted:
szmelc-iso config add pacman.packages htop
szmelc-iso validate && szmelc-iso build --test
```

Every TUI action is a CLI command (the TUI's command bar literally runs them),
so whatever you click you can also script.
