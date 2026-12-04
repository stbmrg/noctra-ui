#!/usr/bin/env bash
# Noctra UI installer (panel for the mieru proxy).
# Supported: Ubuntu 24.04+, Debian 12+, RHEL/Rocky/Alma 9+ (amd64/arm64).
set -euo pipefail

REPO="${NOCTRA_REPO:-stbmrg/noctra-ui}"
REF="${NOCTRA_REF:-refs/heads/main}"
PANEL_VERSION="${NOCTRA_VERSION:-0.1.4}"
BIN_NAME="noctra-ui"
PREFIX="/usr/local/bin"
ETC_DIR="/etc/noctra-ui"
SERVICE="/etc/systemd/system/noctra-ui.service"
PORT="2096"
LISTEN="0.0.0.0"
TLS_CERT=""
TLS_KEY=""
PANEL_URL=""
BINARY=""
FORCE="no"
START="yes"
DRY_RUN="no"
WITH_MITA="no"
MITA_VERSION=""

usage() {
  cat <<EOF
Noctra UI installer (panel for the mieru proxy)

Usage:
  curl -fsSL https://raw.githubusercontent.com/${REPO}/${REF}/install.sh | sudo bash
  sudo bash install.sh [options]

Options:
  --port N            panel port (default 2096)
  --listen ADDR       listen address (default 0.0.0.0)
  --tls-cert PATH     TLS certificate (PEM) to serve the panel over HTTPS
  --tls-key PATH      TLS private key (PEM)
  --panel-url URL     public panel base URL used in subscription links
  --version VERSION   panel version to download (default ${PANEL_VERSION})
  --ref REF           git ref for downloads: main, tag or commit (default ${REF})
  --repo OWNER/REPO   download source repository (default ${REPO})
  --binary PATH       install a local binary instead of downloading
  --with-mita         also install the official mita server package
  --mita-version V    mita version for --with-mita (default: latest)
  --dry-run           download and verify everything, then exit without installing
  --no-start          install but do not start the service
  --force             skip the OS version check
  -h, --help          show this help

Examples:
  curl -fsSL https://raw.githubusercontent.com/${REPO}/${REF}/install.sh | sudo bash
  curl -fsSL https://raw.githubusercontent.com/${REPO}/${REF}/install.sh | sudo bash -s -- --port 2096 --with-mita
EOF
}

log()  { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33mWARN:\033[0m %s\n' "$*" >&2; }
die()  { printf '\033[1;31mERROR:\033[0m %s\n' "$*" >&2; exit 1; }

while [[ $# -gt 0 ]]; do
  case "$1" in
    --port) PORT="${2:?}"; shift 2 ;;
    --listen) LISTEN="${2:?}"; shift 2 ;;
    --tls-cert) TLS_CERT="${2:?}"; shift 2 ;;
    --tls-key) TLS_KEY="${2:?}"; shift 2 ;;
    --panel-url) PANEL_URL="${2:?}"; shift 2 ;;
    --version) PANEL_VERSION="${2:?}"; shift 2 ;;
    --ref) REF="${2:?}"; shift 2 ;;
    --repo) REPO="${2:?}"; shift 2 ;;
    --binary) BINARY="${2:?}"; shift 2 ;;
    --with-mita) WITH_MITA="yes"; shift ;;
    --mita-version) MITA_VERSION="${2:?}"; shift 2 ;;
    --dry-run) DRY_RUN="yes"; shift ;;
    --no-start) START="no"; shift ;;
    --force) FORCE="yes"; shift ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown option: $1 (use --help)" ;;
  esac
done

if [[ "${EUID}" -ne 0 && "$DRY_RUN" != "yes" ]]; then
  die "run as root:
  curl -fsSL https://raw.githubusercontent.com/${REPO}/${REF}/install.sh | sudo bash
or, already root:
  bash <(curl -fsSL https://raw.githubusercontent.com/${REPO}/${REF}/install.sh)"
fi

command -v curl >/dev/null 2>&1 || die "curl is required"
command -v tar  >/dev/null 2>&1 || die "tar is required"

# ---------- OS check ----------
[[ -r /etc/os-release ]] || die "/etc/os-release is missing; unsupported system"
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
    if [[ "${OS_VER%%.*}" -lt 9 && "$FORCE" != "yes" ]]; then
      die "RHEL-compatible 9+ is required (detected $OS_VER). Use --force to override."
    fi ;;
  *)
    if [[ "$FORCE" != "yes" ]]; then
      die "unsupported distribution '$OS_ID'. Use --force to continue anyway."
    fi ;;
esac

# ---------- architecture ----------
case "$(uname -m)" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) die "unsupported architecture: $(uname -m)" ;;
esac
log "Architecture: $ARCH"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

# ---------- binary ----------
SRC=""
if [[ -n "$BINARY" ]]; then
  [[ -f "$BINARY" ]] || die "binary not found: $BINARY"
  SRC="$BINARY"
else
  PANEL_VERSION="${PANEL_VERSION#v}"
  PKG="${BIN_NAME}-linux-${ARCH}.tar.gz"
  BASE="https://raw.githubusercontent.com/${REPO}/${REF}/dist/v${PANEL_VERSION}"
  log "Downloading ${BASE}/${PKG}"
  if ! curl -fsSL --retry 3 --connect-timeout 15 "$BASE/$PKG" -o "$TMP_DIR/$PKG"; then
    die "cannot download ${BASE}/${PKG}
Check that version ${PANEL_VERSION} exists; use --version/--ref, or install a local binary with --binary."
  fi
  if curl -fsSL --retry 2 "$BASE/$PKG.sha256" -o "$TMP_DIR/$PKG.sha256" 2>/dev/null; then
    if command -v sha256sum >/dev/null 2>&1; then
      (cd "$TMP_DIR" && sha256sum -c "$PKG.sha256") || die "SHA256 checksum mismatch"
    else
      warn "sha256sum is unavailable; checksum verification skipped"
    fi
  else
    warn "checksum file is not published; verification skipped"
  fi
  tar -xzf "$TMP_DIR/$PKG" -C "$TMP_DIR"
  SRC="$TMP_DIR/${BIN_NAME}"
fi
[[ -f "$SRC" ]] || die "downloaded package does not contain ${BIN_NAME}"

if [[ "$DRY_RUN" == "yes" ]]; then
  log "Dry run: archive downloaded and verified successfully"
  printf '  binary:  %s\n  target:  %s\n  data:    %s\n  service: %s (%s:%s)\n' \
    "$SRC" "${PREFIX}/${BIN_NAME}" "$ETC_DIR" "$SERVICE" "$LISTEN" "$PORT"
  if [[ "$WITH_MITA" == "yes" ]]; then
    printf '  mita:    would install %s\n' "${MITA_VERSION:-latest}"
  fi
  exit 0
fi

install -m 0755 "$SRC" "${PREFIX}/${BIN_NAME}"
log "Installed ${PREFIX}/${BIN_NAME}"
install -d -m 0700 "$ETC_DIR"

# ---------- optional mita ----------
install_mita() {
  local ver url pkg kind
  ver="${MITA_VERSION#v}"
  if [[ -z "$ver" ]]; then
    log "Resolving the latest mita version…"
    ver="$(curl -fsSL --retry 3 https://api.github.com/repos/enfein/mieru/releases/latest \
      | sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p' | head -n1)"
    [[ -n "$ver" ]] || die "cannot detect the latest mita version; pass --mita-version"
  fi
  if command -v dpkg >/dev/null 2>&1; then
    kind="deb"
    case "$ARCH" in
      amd64) pkg="mita_${ver}_amd64.deb" ;;
      arm64) pkg="mita_${ver}_arm64.deb" ;;
    esac
  elif command -v rpm >/dev/null 2>&1; then
    kind="rpm"
    case "$ARCH" in
      amd64) pkg="mita-${ver}-1.x86_64.rpm" ;;
      arm64) pkg="mita-${ver}-1.aarch64.rpm" ;;
    esac
  else
    die "neither dpkg nor rpm is available"
  fi
  url="https://github.com/enfein/mieru/releases/download/v${ver}/${pkg}"
  log "Installing mita ${ver} (${pkg})"
  curl -fsSL --retry 3 "$url" -o "$TMP_DIR/$pkg" || die "cannot download $url"
  if [[ "$kind" == "deb" ]]; then
    dpkg -i "$TMP_DIR/$pkg"
  else
    rpm -Uvh --force "$TMP_DIR/$pkg"
  fi
  systemctl daemon-reload
  systemctl enable --now mita
  log "mita is installed and running"
}

if [[ "$WITH_MITA" == "yes" ]]; then
  install_mita
fi

# ---------- systemd ----------
EXTRA_ARGS=""
[[ -n "$TLS_CERT" ]] && EXTRA_ARGS+=" --tls-cert ${TLS_CERT}"
[[ -n "$TLS_KEY" ]] && EXTRA_ARGS+=" --tls-key ${TLS_KEY}"
[[ -n "$PANEL_URL" ]] && EXTRA_ARGS+=" --panel-url ${PANEL_URL}"
cat > "$SERVICE" <<EOF
[Unit]
Description=Noctra UI (panel for the mieru proxy)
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
systemctl enable noctra-ui >/dev/null

if [[ "$START" == "yes" ]]; then
  log "Starting Noctra UI on ${LISTEN}:${PORT}"
  systemctl restart noctra-ui
  SCHEME="http"
  [[ -n "$TLS_CERT" ]] && SCHEME="https"
  OK="no"
  for _ in $(seq 1 15); do
    if curl -kfsS "${SCHEME}://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1; then OK="yes"; break; fi
    sleep 1
  done
  if [[ "$OK" != "yes" ]]; then
    journalctl -u noctra-ui -n 40 --no-pager || true
    die "service did not answer /healthz. Check: journalctl -u noctra-ui -e"
  fi
fi

# ---------- summary ----------
IP="$(hostname -I 2>/dev/null | awk '{print $1}')"
[[ -z "$IP" ]] && IP="<server-ip>"
SCHEME="http"
[[ -n "$TLS_CERT" ]] && SCHEME="https"
cat <<EOF

$(printf '\033[1;32mNoctra UI installed\033[0m')

  URL:      ${SCHEME}://${IP}:${PORT}
  Data:     ${ETC_DIR}
  Service:  systemctl status noctra-ui
  Logs:     journalctl -u noctra-ui -f

EOF

if [[ -f "${ETC_DIR}/initial_admin.txt" ]]; then
  echo "First login credentials:"
  sed 's/^/  /' "${ETC_DIR}/initial_admin.txt"
  echo "  (the panel asks to change the password after the first login)"
  echo
fi

if [[ "$START" != "yes" ]]; then
  echo "Service was not started. Start it with: systemctl start noctra-ui"
  echo
fi

cat <<EOF
Next steps:
  1. Open the panel and sign in.
  2. Install or update mita (Diagnostics → Install mita) if it is not installed yet.
  3. Open the TCP/UDP ports configured in Server in your firewall/security group:
       ufw allow ${PORT}/tcp
       ufw allow 42242/tcp
       ufw allow 20200:20210/udp
  4. Create users and import the Hiddify link or subscription URL.

Docs: https://github.com/${REPO}#documentation

EOF


