# Repositories

> Extra package sources, in each distribution's own terms.

```toml
[software]
repos = [
  { name = "docker", server = "https://download.docker.com/linux/debian",
    suite = "trixie", components = ["stable"], key = "keys/docker.asc" },
]
```

```sh
szmelc-iso config add software.repos 'name=https://server/path key=keys/name.asc'
```

| Field | Used by | Meaning |
|-------|---------|---------|
| `name`, `server` | all | identifier and URL |
| `key` | apk, dnf, zypper, apt | public signing key, relative to the project |
| `sig` | all | `required` (default), `optional`, `never` |
| `suite`, `components` | apt | default: the release, `main` |

`{arch}` and `{release}` in `server` are replaced by the distribution's names.
For Arch write `$arch` and `$repo`, which pacman expands; `[pacman] repos` and
`[software] repos` are equivalent there, and the key must be in the host's
pacman keyring.

`build.mirror` replaces the distribution's main mirror.

## Signatures

Packages must be signed unless a repository says otherwise. `sig = "never"`
lets anyone who controls the server, or the connection to it, put anything into
your image; the validator marks it yellow.

The keys of the distributions themselves come from packages on the host
(`distribution-gpg-keys`, `debian-archive-keyring`, `ubuntu-keyring`), so they
are verified by your own package manager.
