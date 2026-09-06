#!/usr/bin/env bash
# Boot the most recent ISO in QEMU and assert it reaches a login prompt.
# Headless + serial so it is verifiable in CI / a background job.
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

szmelc_test() {
  need qemu-system-x86_64
  local iso="${ISO:-$(ls -t "$OUT"/*.iso 2>/dev/null | head -1 || true)}"
  [[ -n "$iso" && -f "$iso" ]] || die "no ISO in $OUT — run 'make build' first"

  local mem="${QEMU_MEM:-4G}" cpus="${QEMU_SMP:-4}"
  local timeout_s="${QEMU_TIMEOUT:-300}"
  local kvm=(); [[ -w /dev/kvm ]] && kvm=(-enable-kvm -cpu host)
  local uefi="${UEFI:-0}" fw=()
  if [[ "$uefi" == "1" ]]; then
    local ovmf=/usr/share/edk2/x64/OVMF_CODE.4m.fd
    [[ -f "$ovmf" ]] || ovmf=/usr/share/OVMF/OVMF_CODE.4m.fd
    fw=(-drive "if=pflash,format=raw,unit=0,readonly=on,file=$ovmf")
  fi

  local fwlabel=BIOS; [[ "$uefi" == "1" ]] && fwlabel=UEFI
  log "booting $(basename "$iso") in QEMU ($fwlabel, headless, ${timeout_s}s cap)"

  local logf; logf="$(mktemp)"
  set +e
  timeout "$timeout_s" qemu-system-x86_64 \
    "${kvm[@]}" "${fw[@]}" \
    -m "$mem" -smp "$cpus" \
    -cdrom "$iso" -boot d \
    -nic none \
    -nographic -serial mon:stdio -no-reboot \
    > "$logf" 2>&1 &
  local qpid=$!

  local ok_re='(archiso login:|Arch Linux .* \(tty|\[rootfs\]# |root@archiso)'
  local found=0 waited=0
  while kill -0 "$qpid" 2>/dev/null; do
    if grep -Eq "$ok_re" "$logf"; then found=1; break; fi
    sleep 3; waited=$((waited+3))
    [[ $waited -ge $timeout_s ]] && break
  done
  kill "$qpid" 2>/dev/null; wait "$qpid" 2>/dev/null
  set -e

  echo "----- last 40 lines of serial -----"
  tail -n 40 "$logf" | tr -d '\r'
  echo "-----------------------------------"

  if [[ $found -eq 1 ]]; then
    ok "ISO booted to a login/shell prompt in ${waited}s"
    rm -f "$logf"
    return 0
  fi
  cp "$logf" "$OUT/last-test-serial.log"
  die "did not observe a login prompt within ${timeout_s}s (full log: $OUT/last-test-serial.log)"
}
