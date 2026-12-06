#!/usr/bin/env bash
# Noctra UI uninstaller.
#
# Remove the panel (keep data and mita):
#   curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash
#
# Full cleanup (panel + /etc/noctra-ui + mita):
#   curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash -s -- --all
set -euo pipefail

PURGE="no"
REMOVE_MITA="no"

usage() {
  cat <<EOF
Noctra UI uninstaller

Usage:
  curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash
  sudo bash uninstall.sh [options]

Options:
  --purge         also delete /etc/noctra-ui (database, secret key, credentials)
  --remove-mita   also remove the mita package, /etc/mita and /var/lib/mita
  --all           same as --purge --remove-mita
  --keep-data     keep /etc/noctra-ui (default)
  --yes           do not ask for confirmation (kept for script compatibility)
  -h, --help      show this help

Without options the panel service and binary are removed, but /etc/noctra-ui and mita stay.
EOF
}

for arg in "$@"; do
  case "$arg" in
    --purge) PURGE="yes" ;;
    --remove-mita) REMOVE_MITA="yes" ;;
    --all) PURGE="yes"; REMOVE_MITA="yes" ;;
    --keep-data) PURGE="no" ;;
    --yes) : ;;
    -h|--help) usage; exit 0 ;;
    *) echo "unknown option: $arg (use --help)" >&2; exit 1 ;;
  esac
done

if [[ "${EUID}" -ne 0 ]]; then
  echo "run as root:" >&2
  echo "  curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash" >&2
  exit 1
fi

log() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }

# ---------- panel ----------
log "Stopping Noctra UI"
systemctl stop noctra-ui 2>/dev/null || true
systemctl disable noctra-ui 2>/dev/null || true
systemctl reset-failed noctra-ui 2>/dev/null || true

rm -f /etc/systemd/system/noctra-ui.service
rm -f /etc/systemd/system/multi-user.target.wants/noctra-ui.service
systemctl daemon-reload

rm -f /usr/local/bin/noctra-ui /usr/local/bin/noctra-ui.bak
log "Removed the Noctra UI service and binary"

# Cascade connectors are separate systemd instances and must not survive the
# panel that owns their configs.
for unit in $(systemctl list-units --all --plain --no-legend 'noctra-cascade@*.service' 2>/dev/null | awk '{print $1}'); do
  systemctl stop "$unit" 2>/dev/null || true
  systemctl disable "$unit" 2>/dev/null || true
  systemctl reset-failed "$unit" 2>/dev/null || true
done
rm -f /etc/systemd/system/noctra-cascade@.service
rm -f /etc/systemd/system/multi-user.target.wants/noctra-cascade@*.service
systemctl daemon-reload
log "Stopped cascade connectors"

if [[ "$PURGE" == "yes" ]]; then
  rm -rf /etc/noctra-ui
  rm -f /etc/sysctl.d/99-noctra-bbr.conf
  rm -f /etc/letsencrypt/renewal-hooks/deploy/noctra-ui.sh
  log "Removed /etc/noctra-ui (database, secret key, credentials)"
else
  log "Data kept in /etc/noctra-ui (use --purge or --all to delete it)"
fi

# ---------- mita ----------
if [[ "$REMOVE_MITA" == "yes" ]]; then
  log "Stopping mita"
  systemctl stop mita 2>/dev/null || true
  systemctl disable mita 2>/dev/null || true
  systemctl reset-failed mita 2>/dev/null || true
  rm -f /etc/systemd/system/multi-user.target.wants/mita.service

  if command -v dpkg >/dev/null 2>&1; then
    if dpkg-query -W -f='${Status}' mita 2>/dev/null | grep -q "install ok installed"; then
      log "Purging the mita package"
      DEBIAN_FRONTEND=noninteractive dpkg --purge mita >/dev/null 2>&1 \
        || apt-get purge -y mita >/dev/null 2>&1 \
        || true
    fi
  elif command -v rpm >/dev/null 2>&1; then
    log "Removing the mita package"
    rpm -e mita >/dev/null 2>&1 || true
  fi

  rm -rf /etc/mita /var/lib/mita /var/run/mita
  rm -f /usr/local/bin/mieru
  systemctl daemon-reload

  if getent passwd mita >/dev/null 2>&1; then
    userdel mita >/dev/null 2>&1 || true
  fi
  if getent group mita >/dev/null 2>&1; then
    groupdel mita >/dev/null 2>&1 || true
  fi

  log "Removed mita, its configuration and metrics"
fi

# ---------- summary ----------
echo
log "Noctra UI uninstalled"
if [[ "$PURGE" != "yes" ]]; then
  echo "  Panel data kept:  /etc/noctra-ui"
  echo "  Delete it later:  sudo rm -rf /etc/noctra-ui"
fi
if [[ "$REMOVE_MITA" != "yes" ]]; then
  echo "  mita kept. Remove it: re-run with --remove-mita or --all"
fi
