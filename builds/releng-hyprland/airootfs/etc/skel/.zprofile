# Auto-start Hyprland tylko na TTY1 i tylko gdy nie ma jeszcze sesji graficznej
if [ "$TTY" = "/dev/tty1" ] && [ -z "$WAYLAND_DISPLAY" ] && [ -z "$DISPLAY" ]; then
  exec Hyprland
fi
