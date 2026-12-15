#!/usr/bin/env bash
# Noctra UI installer (panel for the mieru proxy).
# Supported: Ubuntu 24.04+, Debian 12+, RHEL/Rocky/Alma 9+ (amd64/arm64).
set -euo pipefail

REPO="${NOCTRA_REPO:-stbmrg/noctra-ui}"
REF="${NOCTRA_REF:-refs/heads/main}"
PANEL_VERSION="${NOCTRA_VERSION:-1.2.0}"
LOCAL_ADDR="${NOCTRA_LOCAL_ADDR:-}"
BIN_NAME="noctra-ui"
PREFIX="/usr/local/bin"
ETC_DIR="/etc/noctra-ui"
SERVICE="/etc/systemd/system/noctra-ui.service"
PORT="${NOCTRA_PORT:-2096}"
MIERU_TCP_PORT="${NOCTRA_TCP_PORT:-}"
MIERU_UDP_RANGE="${NOCTRA_UDP_RANGE:-}"
TCP_PORT_SET="no"
UDP_RANGE_SET="no"
LISTEN="0.0.0.0"
TLS_CERT=""
TLS_KEY=""
TLS_MODE="ask" # ask | self | le | ip | none | manual
INSTALL_LANG="${NOCTRA_LANG:-}"
ACME_HOME="${NOCTRA_ACME_HOME:-/root/.acme.sh}"
ACME_EMAIL="${NOCTRA_EMAIL:-}"
PANEL_DOMAIN="${NOCTRA_DOMAIN:-}"
LETSENCRYPT_EMAIL="${NOCTRA_EMAIL:-}"
PANEL_URL=""
BINARY=""
FORCE="no"
START="yes"
DRY_RUN="no"
YES="no"
WITH_MITA="yes"
MITA_VERSION=""
PORT_SET="no"
PUBLIC_IP="$(hostname -I 2>/dev/null | awk '{print $1}' || true)"
[[ -z "$PUBLIC_IP" ]] && PUBLIC_IP="$(hostname -f 2>/dev/null || true)"

usage() {
  cat <<EOF
Noctra UI installer (panel for the mieru proxy)

Usage:
  curl -fsSL https://raw.githubusercontent.com/${REPO}/${REF}/install.sh | sudo bash
  sudo bash install.sh [options]

Options:
  --port N            panel port (default 2096; interactive prompt on a TTY)
  --tcp-port N        mieru TCP port (default: random free port; interactive prompt on a TTY)
  --udp-range A-B     mieru UDP port range (default: random free range; "none" disables UDP)
  --listen ADDR       listen address (default 0.0.0.0)
  --local-addr ADDR   optional localhost-only metrics/health address (e.g. 127.0.0.1:2088)
  --domain DOMAIN     domain for the panel certificate / Let's Encrypt
  --email EMAIL       Let's Encrypt account email (optional)
  --self-signed       generate a self-signed certificate (no prompt)
  --letsencrypt       obtain Let's Encrypt certificate for --domain (no prompt)
  --ip-cert           obtain a short-lived Let's Encrypt certificate for the public IP
                      (alias: --letsencrypt-ip)
  --lang ru|en        installer language (otherwise asks on a TTY)
  --no-tls            serve the panel over HTTP
  --tls-cert PATH     use an existing TLS certificate (PEM)
  --tls-key PATH      use an existing TLS private key (PEM)
  --panel-url URL     public panel base URL used in subscription links
  --version VERSION   panel version to download (default ${PANEL_VERSION})
  --ref REF           git ref for downloads: main, tag or commit (default ${REF})
  --repo OWNER/REPO   download source repository (default ${REPO})
  --binary PATH       install a local binary instead of downloading
  --no-mita           do not install the official mita/mieru package
  --mita-version V    mita/mieru version (default: latest)
  --dry-run           download and verify everything, then exit without installing
  --no-start          install but do not start the service
  --yes               non-interactive: use defaults and do not prompt
  --force             skip the OS version check
  -h, --help          show this help

Examples:
  curl -fsSL https://raw.githubusercontent.com/${REPO}/${REF}/install.sh | sudo bash
  curl -fsSL https://raw.githubusercontent.com/${REPO}/${REF}/install.sh | sudo bash -s -- --port 2096 --domain panel.example.com --email me@example.com
EOF
}

log()  { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33mWARN:\033[0m %s\n' "$*" >&2; }
die()  { printf '\033[1;31mERROR:\033[0m %s\n' "$*" >&2; exit 1; }

say() {
  if [[ "$INSTALL_LANG" == "ru" ]]; then printf '%s' "$2"; else printf '%s' "$1"; fi
}
logt()  { log "$(say "$1" "$2")"; }
warnt() { warn "$(say "$1" "$2")"; }
diet()  { die "$(say "$1" "$2")"; }

choose_language() {
  if [[ -n "$INSTALL_LANG" ]]; then
    case "$INSTALL_LANG" in
      ru|ru_RU|ru-RU|russian|русский) INSTALL_LANG="ru" ;;
      *) INSTALL_LANG="en" ;;
    esac
    return 0
  fi
  if [[ "$YES" == "yes" || "$DRY_RUN" == "yes" || ! -r /dev/tty ]]; then
    INSTALL_LANG="${LANG:-en}"
    INSTALL_LANG="${INSTALL_LANG%%_*}"
    [[ "$INSTALL_LANG" == "ru" ]] || INSTALL_LANG="en"
    return 0
  fi
  printf 'Выберите язык установки / Choose installation language:\n  1) Русский\n  2) English\nВыбор / Choice [1]: ' >/dev/tty
  local answer=""
  read -r answer < /dev/tty || answer=""
  case "${answer:-1}" in
    2|en|EN|English|english) INSTALL_LANG="en" ;;
    *) INSTALL_LANG="ru" ;;
  esac
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --port) PORT="${2:?}"; PORT_SET="yes"; shift 2 ;;
    --tcp-port) MIERU_TCP_PORT="${2:?}"; TCP_PORT_SET="yes"; shift 2 ;;
    --udp-range) MIERU_UDP_RANGE="${2:?}"; UDP_RANGE_SET="yes"; shift 2 ;;
    --listen) LISTEN="${2:?}"; shift 2 ;;
    --local-addr) LOCAL_ADDR="${2:?}"; shift 2 ;;
    --domain) PANEL_DOMAIN="${2:?}"; shift 2 ;;
    --email) LETSENCRYPT_EMAIL="${2:?}"; ACME_EMAIL="${2:?}"; shift 2 ;;
    --self-signed) TLS_MODE="self"; shift ;;
    --letsencrypt) TLS_MODE="le"; shift ;;
    --ip-cert|--letsencrypt-ip) TLS_MODE="ip"; shift ;;
    --lang) INSTALL_LANG="${2:?}"; shift 2 ;;
    --no-tls) TLS_MODE="none"; shift ;;
    --tls-cert) TLS_CERT="${2:?}"; TLS_MODE="manual"; shift 2 ;;
    --tls-key) TLS_KEY="${2:?}"; TLS_MODE="manual"; shift 2 ;;
    --panel-url) PANEL_URL="${2:?}"; shift 2 ;;
    --version) PANEL_VERSION="${2:?}"; shift 2 ;;
    --ref) REF="${2:?}"; shift 2 ;;
    --repo) REPO="${2:?}"; shift 2 ;;
    --binary) BINARY="${2:?}"; shift 2 ;;
    --with-mita) WITH_MITA="yes"; shift ;;
    --no-mita) WITH_MITA="no"; shift ;;
    --mita-version) MITA_VERSION="${2:?}"; shift 2 ;;
    --dry-run) DRY_RUN="yes"; shift ;;
    --no-start) START="no"; shift ;;
    --yes) YES="yes"; shift ;;
    --force) FORCE="yes"; shift ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown option: $1 (use --help)" ;;
  esac
done

choose_language

# Default mieru ports are random free ports: fixed defaults (42242/20200-20210)
# are a well-known fingerprint. Explicit flags or env still take precedence.
port_in_use() {
  local p="$1" proto="${2:-tcp}" out
  command -v ss >/dev/null 2>&1 || return 1
  if [[ "$proto" == "udp" ]]; then
    out="$(ss -H -lun 2>/dev/null || true)"
  else
    out="$(ss -H -ltn 2>/dev/null || true)"
  fi
  printf '%s\n' "$out" | grep -Eq "[:.]${p}([[:space:]]|$)"
}

rand_between() {
  local lo="$1" hi="$2" span=$(( $2 - $1 + 1 )) r=""
  if [[ -r /dev/urandom ]]; then
    r="$(od -An -N4 -tu4 /dev/urandom 2>/dev/null | tr -d '[:space:]')"
  fi
  if [[ ! "${r:-}" =~ ^[0-9]+$ ]]; then
    r="$(( (RANDOM << 15) | RANDOM ))"
  fi
  echo $(( lo + (r % span) ))
}

random_free_tcp_port() {
  local tries=0 p
  while (( tries < 200 )); do
    p="$(rand_between 20000 60000)"
    if (( p == PORT )); then tries=$((tries + 1)); continue; fi
    if ! port_in_use "$p" tcp; then echo "$p"; return 0; fi
    tries=$((tries + 1))
  done
  echo 42242
}

random_free_udp_range() {
  local tries=0 lo hi
  while (( tries < 200 )); do
    lo="$(rand_between 20000 55000)"
    hi=$(( lo + 10 ))
    if (( PORT >= lo && PORT <= hi )); then tries=$((tries + 1)); continue; fi
    if [[ -n "${MIERU_TCP_PORT:-}" ]] && (( MIERU_TCP_PORT >= lo && MIERU_TCP_PORT <= hi )); then
      tries=$((tries + 1)); continue
    fi
    if ! port_in_use "$lo" udp && ! port_in_use "$hi" udp; then echo "${lo}-${hi}"; return 0; fi
    tries=$((tries + 1))
  done
  echo "20200-20210"
}

if [[ -z "$MIERU_TCP_PORT" ]]; then
  MIERU_TCP_PORT="$(random_free_tcp_port)"
fi
if [[ -z "$MIERU_UDP_RANGE" ]]; then
  MIERU_UDP_RANGE="$(random_free_udp_range)"
fi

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
logt "Detected ${PRETTY_NAME:-$OS_ID $OS_VER}" "Обнаружено: ${PRETTY_NAME:-$OS_ID $OS_VER}"
case "$OS_ID" in
  ubuntu)
    if [[ "$(printf '%s\n' "24.04" "$OS_VER" | sort -V | head -n1)" != "24.04" && "$FORCE" != "yes" ]]; then
      diet "Ubuntu 24.04+ is required (detected $OS_VER). Use --force to override." "Требуется Ubuntu 24.04+ (обнаружено $OS_VER). Используйте --force для обхода."
    fi ;;
  debian)
    if [[ "$(printf '%s\n' "12" "${OS_VER%%.*}" | sort -V | head -n1)" != "12" && "$FORCE" != "yes" ]]; then
      diet "Debian 12+ is required (detected $OS_VER). Use --force to override." "Требуется Debian 12+ (обнаружено $OS_VER). Используйте --force для обхода."
    fi ;;
  rhel|centos|rocky|almalinux|fedora)
    if [[ "${OS_VER%%.*}" -lt 9 && "$FORCE" != "yes" ]]; then
      diet "RHEL-compatible 9+ is required (detected $OS_VER). Use --force to override." "Требуется RHEL-совместимая система 9+ (обнаружено $OS_VER). Используйте --force для обхода."
    fi ;;
  *)
    if [[ "$FORCE" != "yes" ]]; then
      diet "unsupported distribution '$OS_ID'. Use --force to continue anyway." "неподдерживаемый дистрибутив '$OS_ID'. Используйте --force, чтобы продолжить."
    fi ;;
esac

# ---------- architecture ----------
case "$(uname -m)" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) diet "unsupported architecture: $(uname -m)" "неподдерживаемая архитектура: $(uname -m)" ;;
esac
logt "Architecture: $ARCH" "Архитектура: $ARCH"

# ---------- interactive setup ----------
if [[ "$YES" != "yes" && "$DRY_RUN" != "yes" && -r /dev/tty ]]; then
  if [[ "$PORT_SET" != "yes" ]]; then
    printf '%s' "$(say 'Panel port' 'Порт панели') [${PORT}]: " >/dev/tty
    read -r _answer < /dev/tty || _answer=""
    [[ -n "${_answer:-}" ]] && PORT="$_answer"
  fi
  if [[ "$TCP_PORT_SET" != "yes" ]]; then
    printf '%s' "$(say "mieru TCP port" "TCP-порт mieru") [${MIERU_TCP_PORT}]: " >/dev/tty
    read -r _answer < /dev/tty || _answer=""
    [[ -n "${_answer:-}" ]] && MIERU_TCP_PORT="$_answer"
  fi
  if [[ "$UDP_RANGE_SET" != "yes" ]]; then
    printf '%s' "$(say "mieru UDP range" "UDP-диапазон mieru") [${MIERU_UDP_RANGE}]: " >/dev/tty
    read -r _answer < /dev/tty || _answer=""
    [[ -n "${_answer:-}" ]] && MIERU_UDP_RANGE="$_answer"
  fi
  if [[ "$TLS_MODE" == "ask" ]]; then
    if [[ "$INSTALL_LANG" == "ru" ]]; then
      printf '\nСертификат HTTPS:\n  1) Let\x27s Encrypt для IP — короткоживущий, автопродление (порт 80 или 443)\n  2) Let\x27s Encrypt для домена\n  3) самоподписанный (браузер покажет предупреждение)\n  4) только HTTP (не рекомендуется)\nВыбор [1]: ' >/dev/tty
    else
      printf '\nHTTPS certificate:\n  1) Let\x27s Encrypt for IP — short-lived, auto-renewing (port 80 or 443)\n  2) Let\x27s Encrypt for a domain\n  3) self-signed (browser warning)\n  4) HTTP only (not recommended)\nChoose [1]: ' >/dev/tty
    fi
    read -r _tls_choice < /dev/tty || _tls_choice=""
    case "${_tls_choice:-1}" in
      2) TLS_MODE="le" ;;
      3) TLS_MODE="self" ;;
      4) TLS_MODE="none" ;;
      *) TLS_MODE="ip" ;;
    esac
  fi
  if [[ "$TLS_MODE" == "le" && -z "$PANEL_DOMAIN" ]]; then
    printf '%s' "$(say "Domain for Let's Encrypt: " "Домен для Let's Encrypt: ")" >/dev/tty
    read -r PANEL_DOMAIN < /dev/tty || PANEL_DOMAIN=""
    if [[ -z "$PANEL_DOMAIN" ]]; then
      warnt "empty domain; falling back to a self-signed certificate" "пустой домен; использую самоподписанный сертификат"
      TLS_MODE="self"
    fi
  fi
  if [[ ( "$TLS_MODE" == "le" || "$TLS_MODE" == "ip" ) && -z "$LETSENCRYPT_EMAIL" ]]; then
    printf '%s' "$(say "Email for Let's Encrypt (optional): " "Email для Let's Encrypt (необязательно): ")" >/dev/tty
    read -r LETSENCRYPT_EMAIL < /dev/tty || LETSENCRYPT_EMAIL=""
    ACME_EMAIL="$LETSENCRYPT_EMAIL"
  fi
fi
if [[ "$TLS_MODE" == "ask" ]]; then
  if [[ -n "$PANEL_DOMAIN" ]]; then
    TLS_MODE="le"
  elif [[ -n "$PUBLIC_IP" ]]; then
    TLS_MODE="ip"
  else
    TLS_MODE="self"
  fi
fi
if [[ "$TLS_MODE" == "ip" && -z "$PUBLIC_IP" ]]; then
  warnt "cannot detect a public IP; using a self-signed certificate" "не удалось определить публичный IP; использую самоподписанный сертификат"
  TLS_MODE="self"
fi
if ! [[ "$PORT" =~ ^[0-9]+$ ]] || (( PORT < 1 || PORT > 65535 )); then
  diet "invalid panel port: $PORT" "неверный порт панели: $PORT"
fi
if ! [[ "$MIERU_TCP_PORT" =~ ^[0-9]+$ ]] || (( MIERU_TCP_PORT < 1025 || MIERU_TCP_PORT > 65535 )); then
  diet "invalid mieru TCP port: $MIERU_TCP_PORT" "неверный TCP-порт mieru: $MIERU_TCP_PORT"
fi
if (( MIERU_TCP_PORT == PORT )); then
  diet "mieru TCP port must differ from the panel port" "TCP-порт mieru должен отличаться от порта панели"
fi
MIERU_UDP_LO=0
MIERU_UDP_HI=0
UFW_UDP_LINE=""
if [[ "$MIERU_UDP_RANGE" != "none" && "$MIERU_UDP_RANGE" != "off" && "$MIERU_UDP_RANGE" != "" ]]; then
  if ! [[ "$MIERU_UDP_RANGE" =~ ^([0-9]+)-([0-9]+)$ ]]; then
    diet "invalid mieru UDP range: $MIERU_UDP_RANGE (use A-B or none)" "неверный UDP-диапазон mieru: $MIERU_UDP_RANGE (A-B или none)"
  fi
  MIERU_UDP_LO="${BASH_REMATCH[1]}"
  MIERU_UDP_HI="${BASH_REMATCH[2]}"
  if (( MIERU_UDP_LO < 1025 || MIERU_UDP_HI > 65535 || MIERU_UDP_LO >= MIERU_UDP_HI )); then
    diet "mieru UDP range must be 1025-65535 and LO < HI" "UDP-диапазон mieru: 1025-65535 и LO < HI"
  fi
  if (( PORT >= MIERU_UDP_LO && PORT <= MIERU_UDP_HI )); then
    diet "panel port must not fall inside the mieru UDP range" "порт панели не должен попадать в UDP-диапазон mieru"
  fi
  UFW_UDP_LINE="       ufw allow ${MIERU_UDP_LO}:${MIERU_UDP_HI}/udp"
else
  MIERU_UDP_RANGE="none"
fi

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
  ASSET_BASE="https://github.com/${REPO}/releases/download/v${PANEL_VERSION}"
  LEGACY_BASE="https://raw.githubusercontent.com/${REPO}/${REF}/dist/v${PANEL_VERSION}"
  logt "Downloading release asset ${ASSET_BASE}/${PKG}" "Скачиваю релизный архив ${ASSET_BASE}/${PKG}"
  # ?download=1 avoids a stale GitHub CDN 404 immediately after publishing a release.
  if ! curl -fsSL --retry 3 --connect-timeout 15 "${ASSET_BASE}/${PKG}?download=1" -o "${TMP_DIR}/${PKG}"; then
    # Keep old installations working for forks that still keep dist/ in git.
    warnt "release asset not found; trying the legacy dist path" "релизный архив не найден; пробую legacy dist"
    if ! curl -fsSL --retry 2 --connect-timeout 15 "${LEGACY_BASE}/${PKG}" -o "${TMP_DIR}/${PKG}"; then
      die "cannot download ${ASSET_BASE}/${PKG}
Check that release v${PANEL_VERSION} has linux-${ARCH} assets; use --version/--ref, or install a local binary with --binary."
    fi
    BASE="$LEGACY_BASE"
  else
    BASE="$ASSET_BASE"
  fi
  if curl -fsSL --retry 2 "${BASE}/${PKG}.sha256?download=1" -o "${TMP_DIR}/${PKG}.sha256" 2>/dev/null; then
    if command -v sha256sum >/dev/null 2>&1; then
      (cd "$TMP_DIR" && sha256sum -c "$PKG.sha256") || die "SHA256 checksum mismatch"
    else
      warnt "sha256sum is unavailable; checksum verification skipped" "sha256sum недоступен; проверка контрольной суммы пропущена"
    fi
  else
    warnt "checksum file is not published; verification skipped" "файл контрольной суммы не опубликован; проверка пропущена"
  fi
  tar -xzf "$TMP_DIR/$PKG" -C "$TMP_DIR"
  SRC="$TMP_DIR/${BIN_NAME}"
fi
[[ -f "$SRC" ]] || die "downloaded package does not contain ${BIN_NAME}"

if [[ "$DRY_RUN" == "yes" ]]; then
  logt "Dry run: archive downloaded and verified successfully" "Dry run: архив скачан и проверен"
  printf '  binary:  %s\n  target:  %s\n  data:    %s\n  service: %s (%s:%s)\n  mieru:   tcp/%s udp/%s\n  tls:     %s\n' \
    "$SRC" "${PREFIX}/${BIN_NAME}" "$ETC_DIR" "$SERVICE" "$LISTEN" "$PORT" "$MIERU_TCP_PORT" "$MIERU_UDP_RANGE" "$TLS_MODE"
  if [[ "$WITH_MITA" == "yes" ]]; then
    printf '  mita:    would install %s\n' "${MITA_VERSION:-latest}"
  fi
  exit 0
fi

install -m 0755 "$SRC" "${PREFIX}/${BIN_NAME}"
logt "Installed ${PREFIX}/${BIN_NAME}" "Установлен ${PREFIX}/${BIN_NAME}"
install -d -m 0700 "$ETC_DIR"

# ---------- optional mita ----------
install_mita() {
  local ver url pkg kind
  ver="${MITA_VERSION#v}"
  if [[ -z "$ver" ]]; then
    logt "Resolving the latest mita version…" "Определяю последнюю версию mita…"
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
  logt "Installing mita ${ver} (${pkg})" "Устанавливаю mita ${ver} (${pkg})"
  curl -fsSL --retry 3 "$url" -o "$TMP_DIR/$pkg" || die "cannot download $url"
  if [[ "$kind" == "deb" ]]; then
    dpkg -i "$TMP_DIR/$pkg"
  else
    rpm -Uvh --force "$TMP_DIR/$pkg"
  fi
  systemctl daemon-reload
  systemctl enable --now mita
  logt "mita is installed and running" "mita установлен и запущен"
}

# The cascade feature uses the mieru client on the entry server. The mita
# package only ships the server binary, so install the matching client binary
# from the same upstream release. A failure leaves the panel usable; the
# cascade card will show a clear "binary not found" error.
install_mieru_client() {
  local ver pkg url
  ver="${MITA_VERSION#v}"
  if [[ -z "$ver" ]]; then
    ver="$(curl -fsSL --retry 3 https://api.github.com/repos/enfein/mieru/releases/latest \
      | sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p' | head -n1)"
  fi
  if [[ -z "$ver" ]]; then
    warnt "cannot detect the mieru client version; cascades will be unavailable" "не удалось определить версию mieru client; каскады будут недоступны"
    return 0
  fi
  pkg="mieru_${ver}_linux_${ARCH}.tar.gz"
  url="https://github.com/enfein/mieru/releases/download/v${ver}/${pkg}"
  logt "Installing mieru client ${ver}" "Устанавливаю mieru client ${ver}"
  if ! curl -fsSL --retry 3 "$url" -o "$TMP_DIR/$pkg"; then
    warnt "cannot download $url; cascades will be unavailable" "не удалось скачать $url; каскады будут недоступны"
    return 0
  fi
  tar -xzf "$TMP_DIR/$pkg" -C "$TMP_DIR" mieru
  install -m 0755 "$TMP_DIR/mieru" "${PREFIX}/mieru"
  logt "Installed ${PREFIX}/mieru" "Установлен ${PREFIX}/mieru"
}

if [[ "$WITH_MITA" == "yes" ]]; then
  install_mita
  install_mieru_client
fi

# ---------- TLS ----------
TLS_DIR="${ETC_DIR}/tls"
PANEL_HOST="${PANEL_DOMAIN:-$PUBLIC_IP}"
if [[ "$TLS_MODE" == "ip" ]]; then
  PANEL_HOST="$PUBLIC_IP"
  PANEL_DOMAIN=""
fi

install_certbot() {
  command -v certbot >/dev/null 2>&1 && return 0
  if command -v apt-get >/dev/null 2>&1; then
    logt "Installing certbot" "Устанавливаю certbot"
    DEBIAN_FRONTEND=noninteractive apt-get update -qq
    DEBIAN_FRONTEND=noninteractive apt-get install -yqq certbot
  elif command -v dnf >/dev/null 2>&1; then
    log "Installing certbot"
    dnf install -y certbot
  else
    return 1
  fi
}

install_acme() {
  local acme="$ACME_HOME/acme.sh"
  if [[ -x "$acme" ]]; then
    return 0
  fi
  logt "Installing acme.sh" "Устанавливаю acme.sh"
  if ! curl -fsSL --retry 3 --connect-timeout 15 https://get.acme.sh -o "$TMP_DIR/acme-install.sh"; then
    return 1
  fi
  local email="${ACME_EMAIL:-${LETSENCRYPT_EMAIL:-admin@noctra-ui.dev}}"
  if ! sh "$TMP_DIR/acme-install.sh" "email=$email" >/tmp/noctra-acme-install.log 2>&1; then
    return 1
  fi
  [[ -x "$acme" ]]
}

acme_issue_ip() {
  local ip="$1" acme="$ACME_HOME/acme.sh" email="${ACME_EMAIL:-${LETSENCRYPT_EMAIL:-admin@noctra-ui.dev}}"
  [[ -n "$ip" && -x "$acme" ]] || return 1
  mkdir -p "$TLS_DIR"
  logt "Requesting a short-lived Let's Encrypt certificate for ${ip}" \
    "Запрашиваю короткоживущий сертификат Let's Encrypt для ${ip}"
  "$acme" --set-default-ca --server letsencrypt >/dev/null 2>&1 || true
  "$acme" --register-account -m "$email" --server letsencrypt >/tmp/noctra-acme-account.log 2>&1 || true
  # RSA keeps IP certificates on the shorter YR1 -> Root YR -> ISRG Root X1
  # chain, which is accepted by more browsers than the ECDSA YE chain.
  if ! "$acme" --issue -d "$ip" --keylength 2048 --standalone --listen-v4 \
      --server letsencrypt --certificate-profile shortlived --days 6 \
      --httpport 80 --force >/tmp/noctra-acme-issue.log 2>&1; then
    warnt "HTTP-01 failed; trying TLS-ALPN-01 on port 443" \
      "HTTP-01 не прошёл; пробую TLS-ALPN-01 на порту 443"
    if command -v ss >/dev/null 2>&1 && ss -lnt '( sport = :443 )' 2>/dev/null | grep -q LISTEN; then
      warnt "TCP port 443 is already in use; TLS-ALPN-01 is unavailable" \
        "TCP-порт 443 уже занят; TLS-ALPN-01 недоступен"
      return 1
    fi
    if ! "$acme" --issue -d "$ip" --keylength 2048 --alpn --tlsport 443 --listen-v4 \
        --server letsencrypt --certificate-profile shortlived --days 6 \
        --force >>/tmp/noctra-acme-issue.log 2>&1; then
      warnt "ACME issuance failed (HTTP-01 and TLS-ALPN-01); see /tmp/noctra-acme-issue.log" \
        "выпуск ACME не удался (HTTP-01 и TLS-ALPN-01); смотрите /tmp/noctra-acme-issue.log"
      return 1
    fi
  fi
  if ! "$acme" --install-cert -d "$ip" \
      --key-file "${TLS_DIR}/panel.key" \
      --fullchain-file "${TLS_DIR}/panel.crt" \
      --reloadcmd "systemctl try-restart noctra-ui >/dev/null 2>&1 || true" \
      >/tmp/noctra-acme-install.log 2>&1; then
    return 1
  fi
  chmod 600 "${TLS_DIR}/panel.key"
  chmod 644 "${TLS_DIR}/panel.crt"
  # Older installers used an ECDSA IP certificate. Leaving its acme.sh config
  # behind would make cron renew and reinstall the ECDSA chain again.
  rm -rf "${ACME_HOME}/${ip}_ecc"
  logt "Trusted IP certificate installed; automatic renewal is enabled" \
    "Доверенный IP-сертификат установлен; автопродление включено"
  return 0
}

self_signed_cert() {
  command -v openssl >/dev/null 2>&1 || diet "openssl is required for a self-signed certificate" "для самоподписанного сертификата нужен openssl"
  mkdir -p "$TLS_DIR"
  local cn="$PANEL_HOST" san
  if [[ "$cn" =~ ^[0-9.]+$ ]]; then
    san="IP:${cn}"
  else
    san="DNS:${cn}"
  fi
  if [[ -n "$PUBLIC_IP" && "$PUBLIC_IP" != "$cn" ]]; then
    san="${san},IP:${PUBLIC_IP}"
  fi
  logt "Generating self-signed certificate for ${cn}" "Создаю самоподписанный сертификат для ${cn}"
  openssl req -x509 -nodes -newkey rsa:2048 -sha256 -days 3650 \
    -keyout "${TLS_DIR}/panel.key" -out "${TLS_DIR}/panel.crt" \
    -subj "/CN=${cn}" -addext "subjectAltName=${san}" >/dev/null 2>&1
  chmod 600 "${TLS_DIR}/panel.key"
  TLS_CERT="${TLS_DIR}/panel.crt"
  TLS_KEY="${TLS_DIR}/panel.key"
}

reuse_le_cert() {
  local domain="$1" live="/etc/letsencrypt/live/${domain}"
  [[ -n "$domain" && -f "${live}/fullchain.pem" && -f "${live}/privkey.pem" ]] || return 1
  command -v openssl >/dev/null 2>&1 || return 1
  openssl x509 -in "${live}/fullchain.pem" -noout -checkend 604800 >/dev/null 2>&1 || return 1
  mkdir -p "$TLS_DIR"
  cp "${live}/fullchain.pem" "${TLS_DIR}/panel.crt"
  cp "${live}/privkey.pem" "${TLS_DIR}/panel.key"
  chmod 644 "${TLS_DIR}/panel.crt"
  chmod 600 "${TLS_DIR}/panel.key"
  TLS_CERT="${TLS_DIR}/panel.crt"
  TLS_KEY="${TLS_DIR}/panel.key"
  logt "Reusing the existing Let's Encrypt certificate for ${domain}" \
    "Переиспользую существующий сертификат Let's Encrypt для ${domain}"
  # Keep the panel certificate in sync with certbot renewals. The hook is
  # idempotent and also used by the normal --domain issuance path below.
  mkdir -p /etc/letsencrypt/renewal-hooks/deploy
  cat > /etc/letsencrypt/renewal-hooks/deploy/noctra-ui.sh <<HOOK
#!/bin/sh
cp "${live}/fullchain.pem" "${TLS_DIR}/panel.crt"
cp "${live}/privkey.pem" "${TLS_DIR}/panel.key"
chmod 600 "${TLS_DIR}/panel.key"
systemctl restart noctra-ui
HOOK
  chmod 755 /etc/letsencrypt/renewal-hooks/deploy/noctra-ui.sh
  return 0
}

prepare_tls() {
  case "$TLS_MODE" in
    none) TLS_CERT=""; TLS_KEY=""; return 0 ;;
    manual)
      [[ -f "$TLS_CERT" && -f "$TLS_KEY" ]] || die "TLS certificate/key not found"
      return 0 ;;
    self) self_signed_cert; return 0 ;;
    ip)
      if command -v ss >/dev/null 2>&1 && ss -lnt '( sport = :80 )' 2>/dev/null | grep -q LISTEN; then
        warnt "TCP port 80 is already in use; HTTP-01 validation may fail. Stop the service on port 80 or use a domain with DNS validation" \
          "TCP-порт 80 уже занят; HTTP-01 может не пройти. Остановите службу на порту 80 или используйте домен с DNS-валидацией"
      fi
      if [[ -z "$PUBLIC_IP" ]]; then
        warnt "no public IP for an IP certificate; using self-signed" "нет публичного IP для сертификата; использую самоподписанный"
        self_signed_cert
        return 0
      fi
      if ! install_acme; then
        warnt "acme.sh is unavailable; using self-signed" "acme.sh недоступен; использую самоподписанный сертификат"
        self_signed_cert
        return 0
      fi
      if acme_issue_ip "$PUBLIC_IP"; then
        TLS_CERT="${TLS_DIR}/panel.crt"
        TLS_KEY="${TLS_DIR}/panel.key"
      else
        warnt "IP certificate failed; using self-signed (browsers will show Not secure, PWA disabled). Check port 80 and /tmp/noctra-acme-issue.log" \
          "не удалось выпустить IP-сертификат; использую самоподписанный (браузер покажет «Небезопасно», PWA отключится). Проверьте порт 80 и /tmp/noctra-acme-issue.log"
        self_signed_cert
      fi
      return 0 ;;
    le)
      [[ -n "$PANEL_DOMAIN" ]] || { warn "no domain for Let's Encrypt; using self-signed"; self_signed_cert; return 0; }
      [[ "$PANEL_DOMAIN" =~ ^[A-Za-z0-9.-]+$ ]] || { warn "invalid domain; using self-signed"; self_signed_cert; return 0; }
      if reuse_le_cert "$PANEL_DOMAIN"; then
        return 0
      fi
      if command -v ss >/dev/null 2>&1 && ss -lnt '( sport = :80 )' 2>/dev/null | grep -q LISTEN; then
        warnt "TCP port 80 is already in use; HTTP-01 validation may fail. Stop the service on port 80 or use DNS validation" \
          "TCP-порт 80 уже занят; HTTP-01 может не пройти. Остановите службу на порту 80 или используйте DNS-валидацию"
      fi
      if ! install_certbot; then
        warnt "certbot is unavailable; using self-signed" "certbot недоступен; использую самоподписанный сертификат"
        self_signed_cert
        return 0
      fi
      logt "Requesting Let's Encrypt certificate for ${PANEL_DOMAIN}" "Запрашиваю сертификат Let's Encrypt для ${PANEL_DOMAIN}"
      local email_args=()
      if [[ -n "$LETSENCRYPT_EMAIL" ]]; then
        email_args=(--email "$LETSENCRYPT_EMAIL")
      else
        email_args=(--register-unsafely-without-email)
      fi
      if certbot certonly --standalone --non-interactive --agree-tos --preferred-challenges http \
          "${email_args[@]}" -d "$PANEL_DOMAIN" >/tmp/noctra-certbot.log 2>&1; then
        mkdir -p "$TLS_DIR"
        cp "/etc/letsencrypt/live/${PANEL_DOMAIN}/fullchain.pem" "${TLS_DIR}/panel.crt"
        cp "/etc/letsencrypt/live/${PANEL_DOMAIN}/privkey.pem" "${TLS_DIR}/panel.key"
        chmod 600 "${TLS_DIR}/panel.key"
        TLS_CERT="${TLS_DIR}/panel.crt"
        TLS_KEY="${TLS_DIR}/panel.key"
        mkdir -p /etc/letsencrypt/renewal-hooks/deploy
        cat > /etc/letsencrypt/renewal-hooks/deploy/noctra-ui.sh <<HOOK
#!/bin/sh
cp "/etc/letsencrypt/live/${PANEL_DOMAIN}/fullchain.pem" "${TLS_DIR}/panel.crt"
cp "/etc/letsencrypt/live/${PANEL_DOMAIN}/privkey.pem" "${TLS_DIR}/panel.key"
chmod 600 "${TLS_DIR}/panel.key"
systemctl restart noctra-ui
HOOK
        chmod 755 /etc/letsencrypt/renewal-hooks/deploy/noctra-ui.sh
      else
        warnt "Let's Encrypt failed; see /tmp/noctra-certbot.log. Falling back to self-signed" "Let's Encrypt не удался; смотрите /tmp/noctra-certbot.log. Использую самоподписанный"
        self_signed_cert
      fi
      return 0 ;;
  esac
}

if [[ "$DRY_RUN" != "yes" ]]; then
  prepare_tls
fi
SCHEME="http"
[[ -n "$TLS_CERT" ]] && SCHEME="https"
if [[ -z "$PANEL_URL" ]]; then
  PANEL_URL="${SCHEME}://${PANEL_HOST}:${PORT}"
fi

# ---------- systemd ----------
EXTRA_ARGS=""
[[ -n "$TLS_CERT" ]] && EXTRA_ARGS+=" --tls-cert ${TLS_CERT}"
[[ -n "$TLS_KEY" ]] && EXTRA_ARGS+=" --tls-key ${TLS_KEY}"
[[ -n "$PANEL_URL" ]] && EXTRA_ARGS+=" --panel-url ${PANEL_URL}"
[[ -n "$LOCAL_ADDR" ]] && EXTRA_ARGS+=" --local-addr ${LOCAL_ADDR}"
cat > "$SERVICE" <<EOF
[Unit]
Description=Noctra UI (panel for the mieru proxy)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=root
ExecStart=${PREFIX}/${BIN_NAME} --addr ${LISTEN}:${PORT} --data-dir ${ETC_DIR}${EXTRA_ARGS}
Environment=NOCTRA_TCP_PORT=${MIERU_TCP_PORT}
Environment=NOCTRA_UDP_RANGE=${MIERU_UDP_RANGE}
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
  logt "Starting Noctra UI on ${LISTEN}:${PORT}" "Запускаю Noctra UI на ${LISTEN}:${PORT}"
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
    diet "service did not answer /healthz. Check: journalctl -u noctra-ui -e" "служба не ответила на /healthz. Проверьте: journalctl -u noctra-ui -e"
  fi
fi

# ---------- summary ----------
if [[ "$INSTALL_LANG" == "ru" ]]; then
  cat <<EOF

$(printf '\033[1;32mNoctra UI установлен\033[0m')

  URL:      ${SCHEME}://${PANEL_HOST}:${PORT}
  Данные:   ${ETC_DIR}
  Служба:   systemctl status noctra-ui
  Логи:     journalctl -u noctra-ui -f
  Меню:     sudo noctra-ui
  Mieru:    TCP ${MIERU_TCP_PORT} · UDP ${MIERU_UDP_RANGE}
EOF
  if [[ "$SCHEME" == "https" && "$TLS_MODE" == "self" ]]; then
    echo "  TLS:      самоподписанный сертификат: браузер покажет «Небезопасно», PWA не установится"
    echo "  PWA:      для установки нужен доверенный сертификат: --ip-cert (порт 80 или 443 свободен и открыт из интернета)"
    echo "            или --domain + --letsencrypt. Переустановка сохраняет данные панели."
  elif [[ "$TLS_MODE" == "ip" ]]; then
    echo "  TLS:      Let's Encrypt для IP, автопродление (порт 80 или 443 для renewal)"
  fi
else
  cat <<EOF

$(printf '\033[1;32mNoctra UI installed\033[0m')

  URL:      ${SCHEME}://${PANEL_HOST}:${PORT}
  Data:     ${ETC_DIR}
  Service:  systemctl status noctra-ui
  Logs:     journalctl -u noctra-ui -f
  Menu:     sudo noctra-ui
  Mieru:    TCP ${MIERU_TCP_PORT} · UDP ${MIERU_UDP_RANGE}
EOF
  if [[ "$SCHEME" == "https" && "$TLS_MODE" == "self" ]]; then
    echo "  TLS:      self-signed certificate: browsers show Not secure and PWA will not install"
    echo "  PWA:      a trusted certificate is required: --ip-cert (port 80 or 443 free and reachable from the internet) or --domain + --letsencrypt."
    echo "            Reinstalling keeps the panel data."
  elif [[ "$TLS_MODE" == "ip" ]]; then
    echo "  TLS:      Let's Encrypt IP certificate, auto-renewing (port 80 or 443 is required for renewal)"
  fi
fi
echo

if [[ -f "${ETC_DIR}/initial_admin.txt" ]]; then
  if [[ "$INSTALL_LANG" == "ru" ]]; then
    echo "Данные для первого входа:"
  else
    echo "First login credentials:"
  fi
  sed 's/^/  /' "${ETC_DIR}/initial_admin.txt"
  if [[ "$INSTALL_LANG" == "ru" ]]; then
    echo "  (панель попросит сменить пароль после первого входа)"
  else
    echo "  (the panel asks to change the password after the first login)"
  fi
  echo
fi

if [[ "$START" != "yes" ]]; then
  if [[ "$INSTALL_LANG" == "ru" ]]; then
    echo "Служба не запущена. Запустите: systemctl start noctra-ui"
  else
    echo "Service was not started. Start it with: systemctl start noctra-ui"
  fi
  echo
fi

if [[ "$INSTALL_LANG" == "ru" ]]; then
  cat <<EOF
Дальше:
  1. Откройте панель и войдите.
  2. Создайте первого пользователя. mieru (mita) уже установлен; прокси запустится автоматически.
     Клиент mieru для каскадов установлен в /usr/local/bin/mieru.
  3. Откройте порты панели и mieru в firewall/security group:
       ufw allow ${PORT}/tcp
       ufw allow ${MIERU_TCP_PORT}/tcp
${UFW_UDP_LINE}
  4. Импортируйте Hiddify-подписку или прямую ссылку.
  5. Обновления mieru — в «Диагностика → Обновить mieru».
  6. Управление панелью — команда sudo noctra-ui.

Документация: https://github.com/${REPO}#documentation

EOF
else
  cat <<EOF
Next steps:
  1. Open the panel and sign in.
  2. Create the first user. mieru (mita) is already installed; the proxy starts automatically after the first user.
     The mieru client used by cascades is installed at /usr/local/bin/mieru.
  3. Open the panel and mieru ports in your firewall/security group:
       ufw allow ${PORT}/tcp
       ufw allow ${MIERU_TCP_PORT}/tcp
${UFW_UDP_LINE}
  4. Import the Hiddify subscription or direct link into your client.
  5. Future mieru updates are available from Diagnostics → Update mieru.
  6. Manage the panel with: sudo noctra-ui

Docs: https://github.com/${REPO}#documentation

EOF
fi


