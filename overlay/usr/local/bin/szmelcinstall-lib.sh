#!/usr/bin/env bash
# SzmelcInstall shared library — dependency-free helpers used by both
# install/szmelcinstall (interactive wizard) and install/genconfig.sh.
#
# Source order matters: this file only defines functions; it runs nothing.
# It intentionally does NOT source lib/common.sh because it ships inside the
# ISO (overlay mapping) where the repo's lib/ is not present.
set -euo pipefail

# --- console helpers (same style as lib/common.sh) ------------------------
_c() { if [[ -t 2 && -z "${NO_COLOR:-}" ]]; then printf '\033[%sm' "$1" >&2; fi; }
log()  { _c '1;34'; printf '::' >&2; _c 0; printf ' %s\n' "$*" >&2; }
ok()   { _c '1;32'; printf ' ok' >&2; _c 0; printf ' %s\n' "$*" >&2; }
warn() { _c '1;33'; printf '  !' >&2; _c 0; printf ' %s\n' "$*" >&2; }
die()  { _c '1;31'; printf '!!' >&2; _c 0; printf ' %s\n' "$*" >&2; exit 1; }

need_tool() { # need_tool <tool> — die with a clear message if missing
  if ! command -v "$1" >/dev/null 2>&1; then
    die "missing required tool: $1 (install it or run with --dry-run)"
  fi
}

# --- prompts ---------------------------------------------------------------
ask() { # ask <var> <prompt> [default] — prompt; empty input uses default
  local var="$1" prompt="$2" def="${3:-}" ans
  if [[ -n "$def" ]]; then
    printf '%s [%s]: ' "$prompt" "$def" >&2
  else
    printf '%s: ' "$prompt" >&2
  fi
  IFS= read -r ans || true
  if [[ -z "$ans" ]]; then ans="$def"; fi
  printf -v "$var" '%s' "$ans"
}

confirm() { # confirm <prompt> — y/n with default no; returns 0 on yes
  local prompt="$1" ans
  printf '%s [y/N]: ' "$prompt" >&2
  IFS= read -r ans || true
  if [[ "$ans" == "y" ]]; then return 0; fi
  if [[ "$ans" == "Y" ]]; then return 0; fi
  return 1
}

# --- execution / dry-run ---------------------------------------------------
DRY_RUN="${DRY_RUN:-0}"

run() { # run <cmd...> — execute; under DRY_RUN=1 print the exact command
  if [[ "$DRY_RUN" == "1" ]]; then
    printf '# dry-run:'
    printf ' %q' "$@"
    printf '\n'
    return 0
  fi
  "$@"
}

run_phase() { # run_phase <phase-name> <cmd...> — header + run/print
  local phase="$1"; shift
  log "phase: $phase"
  if [[ "$DRY_RUN" == "1" ]]; then
    printf '# --- %s ---\n' "$phase"
    run "$@"
    printf '# --- end %s ---\n' "$phase"
    return 0
  fi
  "$@"
}

write_file() { # write_file <path> <lines...> — dry-run aware file writer
  local path="$1"; shift
  if [[ "$DRY_RUN" == "1" ]]; then
    printf '# dry-run: write file %s (%d line(s))\n' "$path" "$#"
    local l
    for l in "$@"; do printf '#   %s\n' "$l"; done
    return 0
  fi
  printf '%s\n' "$@" > "$path"
}

# --- device helpers ---------------------------------------------------------
part_name() { # part_name <disk> <n> — /dev/sda -> sda1, /dev/nvme0n1 -> p1
  local d="$1" n="$2"
  if [[ "$d" =~ [0-9]$ ]]; then
    printf '%sp%s\n' "$d" "$n"
  else
    printf '%s%s\n' "$d" "$n"
  fi
}

# --- answers file ----------------------------------------------------------
# Flat format documented in install/DESIGN.md: `key = value`, comments with #.
declare -A ANS_DEFAULTS=(
  [os.name]="SzmelcOS"       [os.label]="SZMELC"   [os.edition]="base"
  [os.arch]="x86_64"
  [os.bootmodes]="uefi-x64.systemd-boot.esp"
  [mirror.server]=""          [disk.device]=""      [disk.swap]="2G"
  [disk.efi]="yes"            [fs.root]="ext4"      [mount.root]="/mnt"
  [bootloader]="systemd-boot"
  [pacman.packages]="base, linux, linux-firmware, networkmanager, sudo, nano, git"
  [pacman.local_packages]=""
  [user.name]="szmelc"        [user.password]=""    [user.sudo]="yes"
  [user.shell]="/bin/bash"
  [extra.packages]=""
  [first_boot.hostname]="szmelc"
  [first_boot.timezone]="UTC"
  [first_boot.enable_networkmanager]="yes"
)

# canonical, sorted list of answer keys (drives answers_env / write_answers)
ANS_KEYS=(
  bootloader disk.device disk.efi disk.part_efi disk.part_root disk.part_swap
  disk.swap extra.packages first_boot.enable_networkmanager first_boot.hostname
  first_boot.timezone fs.root mirror.server mount.root os.arch os.bootmodes
  os.edition os.label os.name pacman.local_packages pacman.packages user.name
  user.password user.shell user.sudo
)

ans_set() { # ans_set <dotted.key> <value>
  local key="$1" val="$2" safe
  safe="${key//[^A-Za-z0-9_]/_}"
  printf -v "ANS_${safe}" '%s' "$val"
}

ans_get() { # ans_get <dotted.key> [default] — echo value
  local key="$1" safe varname
  safe="${key//[^A-Za-z0-9_]/_}"
  varname="ANS_${safe}"
  if [[ -n "${!varname+x}" ]]; then
    printf '%s\n' "${!varname}"
  else
    printf '%s\n' "${2:-}"
  fi
}

load_answers() { # load_answers <file> — defaults first, then file overrides
  local file="$1" key val line
  for key in "${!ANS_DEFAULTS[@]}"; do
    ans_set "$key" "${ANS_DEFAULTS[$key]}"
  done
  if [[ ! -r "$file" ]]; then return 0; fi
  while IFS= read -r line; do
    line="${line%%#*}"
    if [[ -n "${line//[[:space:]]/}" ]]; then
      if [[ "$line" == *=* ]]; then
        key="${line%%=*}"; val="${line#*=}"
        key="${key#"${key%%[![:space:]]*}"}"; key="${key%"${key##*[![:space:]]}"}"
        val="${val#"${val%%[![:space:]]*}"}"; val="${val%"${val##*[![:space:]]}"}"
        if [[ -n "$key" ]]; then ans_set "$key" "$val"; fi
      fi
    fi
  done < "$file"
}

answers_env() { # answers_env — print every known answer as ANS_* = VALUE
  local key k v
  for key in "${ANS_KEYS[@]}"; do
    k="ANS_${key//[^A-Za-z0-9_]/_}"
    if [[ -n "${!k+x}" ]]; then v="${!k}"; else v=""; fi
    printf '%s=%s\n' "$k" "$v"
  done
}

answers_array() { # answers_array <dotted.key> — comma-split, one per line
  local key="$1" val p
  val="$(ans_get "$key")"
  if [[ -z "$val" ]]; then return 0; fi
  IFS=',' read -ra _parts <<<"$val"
  for p in "${_parts[@]}"; do
    p="${p#"${p%%[![:space:]]*}"}"; p="${p%"${p##*[![:space:]]}"}"
    if [[ -n "$p" ]]; then printf '%s\n' "$p"; fi
  done
}

# --- TOML escaping for genconfig.sh ----------------------------------------
toml_str() { # toml_str <value> — echo a TOML basic string
  local s="$1"
  s="${s//\\/\\\\}"; s="${s//\"/\\\"}"
  printf '"%s"\n' "$s"
}
