#!/bin/sh
# Run Phase 0 Shell Diagnostics + Launch Mesquite into Capability Probe (?probe=1)

SHELL_REPORT="/mnt/us/be_shell_probe.txt"
EXT_DIR="/mnt/us/extensions/be-reader"

{
  echo "=== Bilingual Edition Reader — Kindle Shell Probe ==="
  echo "Date: $(date 2>/dev/null)"
  echo "Uname: $(uname -a 2>/dev/null)"
  echo "Firmware: $(cat /etc/prettyversion.txt 2>/dev/null)"
  echo "ABI check:"
  ls -l /lib/ld-linux* 2>/dev/null
  echo "Memory:"
  grep -E '^(MemTotal|MemFree|MemAvailable|SwapTotal):' /proc/meminfo 2>/dev/null
  echo "Storage (/mnt/us):"
  df -h /mnt/us 2>/dev/null
  echo "Tools:"
  for tool in sqlite3 gst-launch-1.0 gst-inspect-1.0 gst-launch-0.10 aplay mpg123 lipc-get-prop lipc-set-prop lipc-probe curl mesquite eips fbink; do
    printf "  %-16s %s\n" "$tool:" "$(command -v "$tool" 2>/dev/null || echo 'MISSING')"
  done
  echo "=== appreg.db properties for com.lab126.helpapp ==="
  if command -v sqlite3 >/dev/null 2>&1 && [ -f "/var/local/appreg.db" ]; then
    sqlite3 /var/local/appreg.db "SELECT handlerId, name, value FROM properties WHERE handlerId='com.lab126.helpapp';" 2>/dev/null
    echo "=== appreg.db associations for com.lab126.helpapp ==="
    sqlite3 /var/local/appreg.db "SELECT * FROM associations WHERE handlerId='com.lab126.helpapp';" 2>/dev/null
  fi
  echo "=== /var/local/mesquite/help/config.xml ==="
  cat /var/local/mesquite/help/config.xml 2>/dev/null | head -n 60
  echo "=== /var/local/mesquite/ permissions ==="
  ls -ld /var/local/mesquite /var/local/mesquite/help 2>/dev/null
} > "$SHELL_REPORT" 2>&1

exec /bin/sh "$EXT_DIR/bin/start.sh" "--probe"
