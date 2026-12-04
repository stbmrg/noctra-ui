#!/usr/bin/env bash
# Noctra UI uninstaller. Data is kept unless --purge is given.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/uninstall.sh | sudo bash
#   sudo bash uninstall.sh [--purge] [--remove-mita]
set -euo pipefail

PURGE="no"
REMOVE_MITA="no"
for arg in "$@"; do
  case "$arg" in
    --purge) PURGE="yes" ;;
    --remove-mita) REMOVE_MITA="yes" ;;
    -h|--help)
      echo "Usage: sudo bash uninstall.sh [--purge] [--remove-mita]"
      echo "  --purge        also delete /etc/mieru-panel (database, secrets, credentials)"
      echo "  --remove-mita  also remove the mita package and /etc/mita"
      exit 0 ;;
    *) echo "unknown option: $arg" >&2; exit 1 ;;
  esac
done

[[ "${EUID}" -eq 0 ]] || { echo "run as root" >&2; exit 1; }

systemctl stop mieru-panel 2>/dev/null || true
systemctl disable mieru-panel 2>/dev/null || true
rm -f /etc/systemd/system/mieru-panel.service
systemctl daemon-reload
rm -f /usr/local/bin/mieru-panel

if [[ "$PURGE" == "yes" ]]; then
  rm -rf /etc/mieru-panel
  echo "Removed /etc/mieru-panel (database, secrets, credentials)"
fi

if [[ "$REMOVE_MITA" == "yes" ]]; then
  systemctl stop mita 2>/dev/null || true
  if command -v dpkg >/dev/null 2>&1; then
    apt-get remove -y mita 2>/dev/null || dpkg -r mita 2>/dev/null || true
  elif command -v rpm >/dev/null 2>&1; then
    rpm -e mita 2>/dev/null || true
  fi
  rm -rf /etc/mita /var/lib/mita
  echo "Removed mita and its configuration"
fi

echo "Mieru Panel uninstalled."
