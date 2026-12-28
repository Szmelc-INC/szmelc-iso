# Design

szmelc-iso compiles a config into a **plan** (an ordered list of shell steps)
and runs it. Everything else follows from the plan being plain data.

```
szmelc.toml ─ engine ─ spec.Config ─ build.Compile ─ plan.Plan ─┬ Runner (CLI, TUI)
                                        │                        ├ --dry-run, --json
                                        └ distro (catalog,       ├ --script
                                          package managers)      └ podman
```

| Package | Owns |
|---------|------|
| `spec` | the typed config, and nothing else |
| `engine` | merging, validation, the key registry, comment-preserving edits |
| `distro` | the catalog and one bootstrapper per package manager |
| `build` | config → plan: mkarchiso, NixOS, universal, layers, snapshot |
| `plan` | steps, namespaces, execution, script and container export |
| `boot` | QEMU, and what counts as a successful boot |
| `cli`, `tui` | front-ends; no build logic |

## Decisions

**Steps are bash, the compiler is Go.** The work is calling package managers
and image tools; shell is the honest notation for that and can be read, copied
and run by hand. Deciding what to run is typed and tested.

**Every step enters its own namespace.** `host`, `ns` (root of a user, mount
and pid namespace) or `chroot`. Mounts disappear with the step, so a failed
build leaves none behind. File owners are right because every step uses the
same id mapping.

**One live initramfs for all distributions.** Static busybox, the storage
modules of the image's own kernel, and 80 lines of shell. It finds the medium
by a build id, stacks tmpfs on squashfs and starts the real init. This is what
makes a new distribution one table entry, and lets the kernel come from a
different one.

**Limine boots everything the universal builder makes.** One loader and one
config for BIOS, UEFI and all architectures.

**Native builders stay.** mkarchiso and NixOS' isoImage are better at their own
job; `auto` uses them whenever they can do what the config asks.

**A distribution is data.** Family, mirrors, keys, base packages, init. Only
package managers have code. `[distros.<id>]` is the same thing from a config.

**Signatures are mandatory** unless a repository says otherwise, and the root
keys come from packages the host has verified.

**A test proves something.** A login prompt alone does not show that hooks ran,
so the first-boot wrapper reports on the serial console and the test waits for it.

## Rules

- Arch configs from version 1 keep working.
- A claim in the support matrix needs a boot.
- The TUI may not do anything the CLI cannot.
