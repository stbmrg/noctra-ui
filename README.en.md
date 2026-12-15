# Noctra UI

[![Release](https://img.shields.io/github/v/release/stbmrg/noctra-ui?display_name=tag&sort=semver&style=flat-square)](https://github.com/stbmrg/noctra-ui/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-green?style=flat-square)](LICENSE)
[![Go 1.26+](https://img.shields.io/badge/Go-1.26%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](go.mod)
[![Linux amd64/arm64](https://img.shields.io/badge/Linux-amd64%20%7C%20arm64-2ea043?style=flat-square&logo=linux&logoColor=white)](https://github.com/stbmrg/noctra-ui/releases)
[![Release build](https://github.com/stbmrg/noctra-ui/actions/workflows/release.yml/badge.svg)](https://github.com/stbmrg/noctra-ui/actions/workflows/release.yml)
[![Discussions](https://img.shields.io/badge/Discussions-open-6f5cff?style=flat-square&logo=github)](https://github.com/stbmrg/noctra-ui/discussions)

[🇷🇺 Русский](README.md) · 🇺🇸 **English**

Web control panel for the [mieru](https://github.com/enfein/mieru) proxy (`mita`).
A lightweight single-binary alternative to 3x-ui for one protocol: users, quotas, traffic,
TCP/UDP transports, subscriptions and Hiddify/Clash-compatible configurations.

> **Noctra UI 1.2.0 is the stable release.** WARP section (mita traffic via Cloudflare WARP), CLI (`status`/`doctor`, `show` with OSC52, user management, `--dry-run`), mita rollback on failed updates and random free mieru ports in the installer; mieru 3.41.0 support. Builds of upcoming changes are published at [noctra-ui-dev/releases/tag/beta](https://github.com/stbmrg/noctra-ui-dev/releases/tag/beta).
>
> mieru management, nodes, subscriptions, Telegram, IP limits and Scanner Shield in one binary — no Xray, no extra stack.

## Why Noctra UI

- **Built for mieru.** The official `mita`, TCP/UDP, traffic patterns, ports and ranges, mieru updates — no Xray, no extra stack.
- **For networks with DPI.** TCP and UDP together, client-side port hopping across a range, traffic pattern (including the TSPU preset against the ~16 KB cutoff), MTU and mandatory user hint (mieru 3.41.0+); Scanner Shield and the subscription guard against scanners and leaks.
- **One binary, minimal operations.** SQLite, systemd, one-command install, an SSH menu, backups and updates with a pre-update backup and automatic rollback.
- **Safe rollouts.** Managed nodes with per-node passwords and HTTPS pinning, revisions, commit-confirm, a test node and automatic rollback.
- **Clients and subscriptions.** Hiddify/sing-box, mihomo/Clash, `mieru://`, QR codes, several servers with failover and “Russia direct”.
- **Clear control.** TOTP, audit, Prometheus/Zabbix, diagnostics, sessions, Telegram notifications and user self-service.

## Features

- **One-command installation** on Ubuntu 24.04+, Debian 12+, RHEL/Rocky 9+ (amd64/arm64): asks for the language and panel port, and offers a trusted short-lived Let’s Encrypt IP certificate (auto-renewed by `acme.sh`), Let’s Encrypt for a domain, or self-signed.
- **Automatic mieru install (mita and the mieru client)** during panel setup; updates from the **Updates** section and automatic checks when signing in.
- **Update center**: short panel version on the dashboard, GitHub release checks, one-click panel install with SHA256 verification, and stable mieru versions selected for update or rollback.
- **Backups**: manual and scheduled (daily/3 days/weekly/monthly after 04:00), 3 copies, a separate pre-update backup, archive download/upload and restore to a new IP without carrying old TLS certificates.
- **SSH management**: `sudo noctra-ui` opens a menu with service status, start/stop/restart, **current** access credentials, password reset, a full uninstall, panel reinstall and panel/mieru updates with a backup first.
- **Users**: create, edit, enable/disable, delete, password generation, rolling quotas (days + GB),
  expiry date, `allowPrivateIP`/`allowLoopbackIP`, notes, tags, bulk operations, CSV/JSON import/export,
  subscription tokens.
  When there are no active users, the dashboard and Diagnostics show a prompt to create the first one.
- **Transports**: explicit TCP and UDP switches with independent port lists and a guard that
  prevents disabling both transports or leaving an enabled transport without ports.
- **Sign-in security**: TOTP/2FA with recovery codes, trusted proxies and real client IP,
  and a separate subscriptions path with legacy `/sub/` compatibility.
- **Client routing**: Russia-direct mode for Clash/mihomo, Russian rule sets, an MIT-only
  rules mirror and custom direct/proxy/block lists.
- **Traffic**: 1/7/30-day usage from `mita get users`, quota status, 30-day trend chart.
- **WARP**: exit mode — direct or via Cloudflare WARP (mita traffic exits through Cloudflare so websites do not see the server IP); actual exit IP checks.
- **CLI**: `status`/`doctor` (JSON and exit codes), `show <user>` (link/JSON/mihomo/sing-box + OSC52 clipboard copy), user management (`user add/del/passwd/quota/list`) with `--dry-run` and a single-instance lock.
- **Client configs**: Hiddify/sing-box JSON, mihomo/Clash Meta YAML, official `mieru://` (protobuf),
  `mierus://` (simple), `client.json`, QR codes and per-user subscriptions.
- **Server settings**: ports and ranges, listen address, MTU, DNS policy and static hosts,
  metrics interval, TCP idle timeout, traffic patterns (including mieru 3.41.0 extended fragmentation); configuration history
  with diff and rollback.
- **Monitoring**: token-protected Prometheus `/metrics` and JSON `/api/monitoring`, plus a ready Zabbix template.
- **Server dashboard**: CPU and per-core, memory and swap, disk and I/O, network, TCP/UDP sockets, uptime,
  load, processes, one-hour metric history and live updates.
- **Updates**: panel (stable/beta) and mieru (stable), release notes, automatic checks, panel and mita auto-update with pre-update backup and auto-rollback.
- **Diagnostics**: mieru/systemd status, service-status check, NTP, BBR, listening ports, metrics, journal,
  audit log, reload/restart/stop/start.
- **Network checks**: ping a domain/IP, TCP port check (telnet-like) and traceroute from the panel.
- **Connections**: a separate page for SOCKS5 proxies, Direct/Block/Via cascade rules and a server cascade
  A → B through a local mieru connector (no public SOCKS5 between the servers).
- **Web SSH terminal**: connect from the panel to another server; credentials stay in an encrypted browser vault.
- **PWA**: install the panel as an app from Chrome/Edge/Safari (requires HTTPS).
- **IP limits and Scanner Shield**: subscription guard by unique IPs, a global nftables limit, per-install random traps and scanner bans.
- **Security**: bcrypt admin password, an AES-256-GCM encrypted copy for the management menu, sessions with CSRF, login rate limit, client-password encryption, CSP, audit trail.
- **RU/EN** interface with a localized date picker, dark/light theme, online status, sticky save bar, BBR toggle, responsive layout, no CDN or external assets.

## Source code and build

The project is fully open: panel source, templates, static assets and the installer are in this
repository.

```bash
git clone https://github.com/stbmrg/noctra-ui.git
cd noctra-ui
go build -trimpath -ldflags "-s -w -X github.com/stbmrg/noctra-ui/internal/config.Version=dev" \
  -o build/noctra-ui ./cmd/noctra-ui
go build -trimpath -ldflags "-s -w -X github.com/stbmrg/noctra-ui/internal/config.Version=dev" \
  -o build/noctra-node ./cmd/noctra-node
```

Go 1.26+ is required. Run `go vet ./... && go test ./...` before building.

Release workflow: [`.github/workflows/release.yml`](.github/workflows/release.yml).

## Screenshots

<details>
<summary>Show interface screenshots</summary>

| | |
|---|---|
| ![Dashboard](docs/screenshots/dashboard.png) | ![Users](docs/screenshots/users.png) |
| ![User](docs/screenshots/user-detail.png) | ![Server](docs/screenshots/server.png) |
| ![Settings, English](docs/screenshots/settings-en.png) | ![Diagnostics and checks](docs/screenshots/diagnostics.png) |
| ![Connections](docs/screenshots/outbounds.png) | ![SSH terminal](docs/screenshots/terminal.png) |
| ![Mobile](docs/screenshots/mobile.png) | ![Scanner Shield](docs/screenshots/scanner-shield.png) |

</details>

## Install in one command

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh | sudo bash
```

With options (non-interactive):

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh \
  | sudo bash -s -- --port 2096
```

Already root:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh)
```

The installer downloads a release archive from this repository's Release Assets, verifies its SHA256,
installs `/usr/local/bin/noctra-ui`, creates `/etc/noctra-ui` (0700), writes a systemd unit,
starts the panel and prints the generated administrator credentials. It first asks for the language,
the panel port, the mieru TCP port and UDP range, then offers a trusted short-lived Let’s Encrypt IP
certificate, a domain certificate, or self-signed. The official `mita` package is installed automatically; the panel checks for panel and mieru updates
automatically when signing in, and the **Updates** section shows versions and available actions.

| Option | Description |
|---|---|
| `--port N` | panel port (default `2096`, prompted interactively) |
| `--tcp-port N` | mieru TCP port (default: random free port, prompted interactively; first install only) |
| `--udp-range A-B` | mieru UDP range (default: random free range; `none` disables UDP) |
| `--listen ADDR` | listen address (default `0.0.0.0`) |
| `--domain DOMAIN`, `--email EMAIL` | Let’s Encrypt certificate for a domain |
| `--ip-cert` | trusted short-lived Let’s Encrypt certificate for the public IP |
| `--self-signed`, `--letsencrypt`, `--no-tls` | certificate mode (prompted by default) |
| `--lang ru\|en` | installer language, skipping the interactive question |
| `--tls-cert PATH`, `--tls-key PATH` | serve the panel over HTTPS |
| `--panel-url URL` | public base URL used in subscription links |
| `--no-mita [--mita-version V]` | skip the automatic mieru server (`mita`) install |
| `--version V`, `--ref REF` | panel version / git ref to download |
| `--binary PATH` | install a local binary (offline) |
| `--dry-run` | download and verify the archive, then exit without installing |
| `--no-start`, `--force` | do not start the service / skip OS check |

After installation:

1. Open `https://SERVER_IP:2096` and sign in with the credentials printed by the installer
   (also stored in `/etc/noctra-ui/initial_admin.txt`).
2. Change the password when prompted.
3. Create the first user — mieru starts automatically.
4. Open the panel and mieru ports in your firewall/security group (`2096/tcp` and the mieru
   ports printed by the installer; by default it picks a random free TCP port and UDP range).
5. Create users and import the Hiddify link or subscription URL.
6. Manage the panel with `sudo noctra-ui`; **Access details** shows the URL, login and initial
   password if it has not been changed yet.

Full instructions: [Installation](docs/en/installation.md) ·
[Configuration](docs/en/configuration.md) · [CLI](docs/en/cli.md) · [Server cascade](docs/en/cascades.md) ·
[Clients](docs/en/clients.md).

## Uninstall

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/uninstall.sh | sudo bash
```

Full cleanup, including panel data and mita:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/uninstall.sh | sudo bash -s -- --all
```

Without options the service and binary are removed; `/etc/noctra-ui` and mita stay.
Full guide: [Uninstall](docs/en/uninstall.md).

## Compatibility

| Client | mieru | How to connect |
|---|---|---|
| **Hiddify** (Android/iOS/Windows/macOS/Linux) | yes | `/sub/<token>/hiddify` (sing-box JSON with a mieru outbound) or the Hiddify link |
| Karing, ClashMi, Clash Verge Rev, Shadowrocket, ClashMetaForAndroid, husi | yes | `/sub/<token>/clash` (mihomo YAML) or mieru links |
| Official mieru client | yes | `mieru://` (protobuf) or `mierus://` (simple) |
| Clients without mihomo/mieru support | no | upstream sing-box has no mieru |

For Hiddify ≤ 5.5.5 set an **IP** (not a domain) as the public host: those versions do not resolve
domains inside a mieru profile.

## Documentation

| English | Русский |
|---|---|
| [Documentation index](docs/en/index.md) | [Оглавление документации](docs/ru/index.md) |
| [Installation](docs/en/installation.md) | [Установка](docs/ru/installation.md) |
| [Uninstall](docs/en/uninstall.md) | [Удаление](docs/ru/uninstall.md) |
| [Server and users](docs/en/configuration.md) | [Сервер и пользователи](docs/ru/configuration.md) |
| [Bulk operations](docs/en/users-bulk.md) | [Массовые операции](docs/ru/users-bulk.md) |
| [Configuration history](docs/en/config-history.md) | [История конфигурации](docs/ru/config-history.md) |
| [Monitoring](docs/en/monitoring.md) | [Мониторинг](docs/ru/monitoring.md) |
| [Updates](docs/en/updates.md) | [Обновления](docs/ru/updates.md) |
| [Clients](docs/en/clients.md) | [Клиенты](docs/ru/clients.md) |
| [Subscriptions](docs/en/subscriptions.md) | [Подписки](docs/ru/subscriptions.md) |
| [Operations and security](docs/en/operations.md) | [Эксплуатация и безопасность](docs/ru/operations.md) |
| [Backups](docs/en/backups.md) | [Резервные копии](docs/ru/backups.md) |
| [Architecture](docs/en/architecture.md) | [Архитектура](docs/ru/architecture.md) |
| [Russia: blocking reality](docs/en/russia.md) | [Россия: блокировки](docs/ru/russia.md) |
| [Troubleshooting and FAQ](docs/en/troubleshooting.md) | [Диагностика и FAQ](docs/ru/troubleshooting.md) |

## Security in short

The administrator password is hashed with bcrypt. Sessions are HttpOnly/SameSite cookies with
per-session CSRF tokens and a login rate limit. Client passwords must be recoverable to build links,
so they are encrypted with AES-256-GCM using `/etc/noctra-ui/secret.key` (0600). Put the panel
behind HTTPS, restrict its port by IP/VPN, and back up `/etc/noctra-ui` together with the key.

## Discussions

For setup questions, configuration help and feature ideas, use
[GitHub Discussions](https://github.com/stbmrg/noctra-ui/discussions). Reproducible bugs are best
reported through [Issues](https://github.com/stbmrg/noctra-ui/issues).

## Status

The current stable version is **1.2.0**. The `dev` branch carries the same version; upcoming changes are published as beta builds. The first full release was **0.8.0**. The source code is open; release archives are built in GitHub Actions and
published as Release Assets. See [CHANGELOG.md](CHANGELOG.md) for the full list of changes. You can inspect
the source and build the panel yourself before installing it.

## License

MIT. mieru/mita is licensed under GPL-3.0 and installed as a separate package.

