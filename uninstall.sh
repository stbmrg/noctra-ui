#!/usr/bin/env bash
# Noctra UI uninstaller. Data is kept unless --purge is given.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash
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
      echo "  --purge        also delete /etc/noctra-ui (database, secrets, credentials)"
      echo "  --remove-mita  also remove the mita package and /etc/mita"
      exit 0 ;;
    *) echo "unknown option: $arg" >&2; exit 1 ;;
  esac
done

[[ "${EUID}" -eq 0 ]] || { echo "run as root" >&2; exit 1; }

systemctl stop noctra-ui 2>/dev/null || true
systemctl disable noctra-ui 2>/dev/null || true
rm -f /etc/systemd/system/noctra-ui.service
systemctl daemon-reload
rm -f /usr/local/bin/noctra-ui

if [[ "$PURGE" == "yes" ]]; then
  rm -rf /etc/noctra-ui
  echo "Removed /etc/noctra-ui (database, secrets, credentials)"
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

echo "Noctra UI uninstalled."
