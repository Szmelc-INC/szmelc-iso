#!/usr/bin/env bash

# Base paths
BASE="$(pwd)"
TARGET="$BASE/airootfs/szmelc/skel"
DEVEL="$BASE/DEVEL"
ZSHRC="$TARGET/.zshrc"
DEV_LINE='source $HOME/.dev/devel.zsh'

export BASE TARGET DEVEL ZSHRC DEV_LINE

# Color helpers (bash + zsh compatible)
green='\033[32m'
red='\033[31m'
reset='\033[0m'

color_bool() {
  if [ "$1" = true ]; then
    printf '%btrue%b' "$green" "$reset"
  else
    printf '%bfalse%b' "$red" "$reset"
  fi
}

# -------------------------------------------------
# Actions
# -------------------------------------------------
do_clean() {
  echo
  echo "[CLEAN] Removing 'source \$HOME/.dev/devel.zsh' from $ZSHRC (if present)..."
  if [ -f "$ZSHRC" ]; then
    sed -i '/^source \$HOME\/\.dev\/devel\.zsh$/d' "$ZSHRC"
  else
    echo "  .zshrc not found at $ZSHRC (nothing to clean)."
  fi

  echo "[CLEAN] Removing $TARGET/.dev directory (if present)..."
  if [ -d "$TARGET/.dev" ]; then
    rm -rf "$TARGET/.dev"
    echo "  Removed $TARGET/.dev"
  else
    echo "  No $TARGET/.dev directory."
  fi

  echo
  echo "Clean mode applied."
}

do_devel() {
  echo
  echo "[DEVEL] Ensuring dev hook is present in $ZSHRC..."
  if [ -f "$ZSHRC" ]; then
    if ! grep -qxF "$DEV_LINE" "$ZSHRC" >/dev/null 2>&1; then
      echo "$DEV_LINE" >> "$ZSHRC"
      echo "  Appended: $DEV_LINE"
    else
      echo "  Line already present, not adding duplicate."
    fi
  else
    echo "  .zshrc not found at $ZSHRC, cannot inject dev hook."
  fi

  echo "[DEVEL] Syncing $DEVEL/.dev -> $TARGET/.dev..."
  if [ -d "$DEVEL/.dev" ]; then
    rm -rf "$TARGET/.dev"
    cp -a "$DEVEL/.dev" "$TARGET/"
    echo "  Copied $DEVEL/.dev to $TARGET/.dev"
  else
    echo "  Source $DEVEL/.dev does not exist."
  fi

  echo
  echo "Devel mode applied."
}

# -------------------------------------------------
# Status detection
# -------------------------------------------------
compute_status() {
  dev_line_present=false
  dev_dir_present=false
  dev_dirs_match=false

  # 1) .zshrc contains the dev line
  if [ -f "$ZSHRC" ] && grep -qxF "$DEV_LINE" "$ZSHRC" >/dev/null 2>&1; then
    dev_line_present=true
  fi

  # 2) $TARGET/.dev exists
  if [ -d "$TARGET/.dev" ]; then
    dev_dir_present=true
  fi

  # 3) Compare directories deeply if both exist
  if [ -d "$TARGET/.dev" ] && [ -d "$DEVEL/.dev" ]; then
    if diff -qr "$DEVEL/.dev" "$TARGET/.dev" >/dev/null 2>&1; then
      dev_dirs_match=true
    fi
  fi

  # Combined status
  if [ "$dev_line_present" = true ] && \
     [ "$dev_dir_present" = true ] && \
     [ "$dev_dirs_match" = true ]; then
    dev_status=true
  else
    dev_status=false
  fi
}

print_status() {
  echo "PATHS:"
  echo "  BASE   = $BASE"
  echo "  TARGET = $TARGET"
  echo "  DEVEL  = $DEVEL"
  echo

  echo "STATUS:"
  printf "  zshrc hook present:      %s\n" "$(color_bool "$dev_line_present")"
  printf "  dev directory present:   %s\n" "$(color_bool "$dev_dir_present")"
  printf "  dev content up to date:  %s\n" "$(color_bool "$dev_dirs_match")"
  echo
  printf "  DEVELOPMENT BUILD:       %s\n" "$(color_bool "$dev_status")"
  echo
}

# -------------------------------------------------
# Flag parsing
# -------------------------------------------------
mode=""
case "$1" in
  --clean)  mode="clean" ;;
  --dev)    mode="devel" ;;
  --status) mode="status" ;;
  "" )      mode="" ;;  # interactive
  * )
    echo "Unknown option: $1"
    echo "Usage: $0 [--clean|--dev|--status]"
    exit 1
    ;;
esac

# Always compute & print status once
compute_status
print_status

# Fast paths for flags
case "$mode" in
  status)
    # only status, no action
    exit 0
    ;;
  clean)
    do_clean
    exit 0
    ;;
  devel)
    do_devel
    exit 0
    ;;
esac

# =====================================================
# Interactive mode if no flags
# =====================================================
echo "Choose mode:"
echo "  [1] Clean  - remove dev hook and .dev directory"
echo "  [2] Devel  - enable dev hook and sync .dev"
printf "Selection [1/2]: "
read -r choice

case "$choice" in
  1|"clean"|"Clean")
    do_clean
    ;;
  2|"devel"|"Devel")
    do_devel
    ;;
  *)
    echo
    echo "Invalid choice: '$choice' (expected 1 or 2). Aborting."
    exit 1
    ;;
esac
