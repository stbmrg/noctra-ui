#!/usr/bin/env bash
# Mieru Panel installer. Supports Ubuntu 24.04+, Debian 12+, RHEL/Rocky 9+.
set -euo pipefail

REPO="${MP_REPO:-stbmrg/mieru-panel}"
BIN_NAME="mieru-panel"
PREFIX="/usr/local/bin"
ETC_DIR="/etc/mieru-panel"
SERVICE="/etc/systemd/system/mieru-panel.service"
PORT="2096"
LISTEN="0.0.0.0"
TLS_CERT=""
TLS_KEY=""
PANEL_URL=""
BINARY=""
FORCE="no"
START="yes"

usage() {
  cat <<EOF
Usage: sudo ./install.sh [options]
  --port N          panel port (default 2096)
  --listen ADDR     listen address (default 0.0.0.0)
  --tls-cert PATH   TLS certificate (PEM)
  --tls-key PATH    TLS private key (PEM)
  --panel-url URL   public base URL used in subscription links
  --binary PATH     install a local binary instead of downloading a release
  --force           skip OS version check
  --no-start        do not start the service
  -h, --help        show this help
EOF
}

log() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
die() { printf '\033[1;31mERROR:\033[0m %s\n' "$*" >&2; exit 1; }

while [[ $# -gt 0 ]]; do
  case "$1" in
    --port) PORT="${2:?}"; shift 2 ;;
    --listen) LISTEN="${2:?}"; shift 2 ;;
    --tls-cert) TLS_CERT="${2:?}"; shift 2 ;;
    --tls-key) TLS_KEY="${2:?}"; shift 2 ;;
    --panel-url) PANEL_URL="${2:?}"; shift 2 ;;
    --binary) BINARY="${2:?}"; shift 2 ;;
    --force) FORCE="yes"; shift ;;
    --no-start) START="no"; shift ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown option: $1" ;;
  esac
done

[[ "${EUID}" -eq 0 ]] || die "run as root: sudo ./install.sh"

# ---------- OS check ----------
. /etc/os-release
OS_ID="${ID:-}"
OS_VER="${VERSION_ID:-0}"
log "Detected ${PRETTY_NAME:-$OS_ID $OS_VER}"
case "$OS_ID" in
  ubuntu)
    if [[ "$(printf '%s\n' "24.04" "$OS_VER" | sort -V | head -n1)" != "24.04" && "$FORCE" != "yes" ]]; then
      die "Ubuntu 24.04+ is required (detected $OS_VER). Use --force to override."
    fi ;;
  debian)
    if [[ "$(printf '%s\n' "12" "${OS_VER%%.*}" | sort -V | head -n1)" != "12" && "$FORCE" != "yes" ]]; then
      die "Debian 12+ is required (detected $OS_VER). Use --force to override."
    fi ;;
  rhel|centos|rocky|almalinux|fedora)
    MAJOR="${OS_VER%%.*}"
    if [[ "${MAJOR:-0}" -lt 9 && "$FORCE" != "yes" ]]; then
      die "RHEL-compatible 9+ is required (detected $OS_VER). Use --force to override."
    fi ;;
  *)
    log "Unsupported distribution '$OS_ID'; continuing anyway (use at your own risk)" ;;
esac

# ---------- architecture ----------
case "$(uname -m)" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) die "unsupported architecture: $(uname -m)" ;;
esac
log "Architecture: $ARCH"

# ---------- binary ----------
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT
SRC=""
if [[ -n "$BINARY" ]]; then
  [[ -f "$BINARY" ]] || die "binary not found: $BINARY"
  SRC="$BINARY"
else
  for candidate in "./${BIN_NAME}-linux-${ARCH}" "./${BIN_NAME}" "/tmp/${BIN_NAME}-linux-${ARCH}"; do
    if [[ -f "$candidate" ]]; then SRC="$candidate"; break; fi
  done
fi
if [[ -z "$SRC" ]]; then
  URL="https://github.com/${REPO}/releases/latest/download/${BIN_NAME}-linux-${ARCH}"
  log "Downloading $URL"
  if ! curl -fSL --retry 3 --connect-timeout 15 "$URL" -o "$TMP_DIR/${BIN_NAME}"; then
    die "cannot download the release binary. Build it with 'make build-linux' and pass --binary ./build/${BIN_NAME}-linux-${ARCH}"
  fi
  SRC="$TMP_DIR/${BIN_NAME}"
fi
install -m 0755 "$SRC" "${PREFIX}/${BIN_NAME}"
log "Installed ${PREFIX}/${BIN_NAME}"

# ---------- data dir ----------
install -d -m 0700 "$ETC_DIR"

# ---------- systemd ----------
EXTRA_ARGS=""
[[ -n "$TLS_CERT" ]] && EXTRA_ARGS+=" --tls-cert ${TLS_CERT}"
[[ -n "$TLS_KEY" ]] && EXTRA_ARGS+=" --tls-key ${TLS_KEY}"
[[ -n "$PANEL_URL" ]] && EXTRA_ARGS+=" --panel-url ${PANEL_URL}"
cat > "$SERVICE" <<EOF
[Unit]
Description=Mieru Panel
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=root
ExecStart=${PREFIX}/${BIN_NAME} --addr ${LISTEN}:${PORT} --data-dir ${ETC_DIR}${EXTRA_ARGS}
Restart=on-failure
RestartSec=3
PrivateTmp=true
ProtectHome=true
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable mieru-panel >/dev/null

if [[ "$START" == "yes" ]]; then
  log "Starting mieru-panel on ${LISTEN}:${PORT}"
  systemctl restart mieru-panel
  sleep 2
  if ! systemctl is-active --quiet mieru-panel; then
    journalctl -u mieru-panel -n 40 --no-pager || true
    die "service failed to start"
  fi
fi

# ---------- summary ----------
IP="$(hostname -I 2>/dev/null | awk '{print $1}')"
[[ -z "$IP" ]] && IP="<server-ip>"
cat <<EOF

$(printf '\033[1;32mMieru Panel installed\033[0m')

  URL:      http${TLS_CERT:+s}://${IP}:${PORT}
  Data:     ${ETC_DIR}
  Service:  systemctl status mieru-panel

EOF

if [[ -f "${ETC_DIR}/initial_admin.txt" ]]; then
  echo "First login credentials:"
  sed 's/^/  /' "${ETC_DIR}/initial_admin.txt"
  echo "  (change the password after the first login)"
  echo
fi

cat <<EOF
Next steps:
  1. Open the panel and sign in.
  2. Go to Diagnostics and install/update mita if it is not installed yet.
  3. Add TCP and UDP ports in Server, then open them in the firewall/security group:
       ufw allow ${PORT}/tcp
       ufw allow 42242/tcp
       ufw allow 20200:20210/udp
  4. Create users and hand out the Hiddify link or subscription URL.

EOF
