# Noctra UI

**English** · [Русский](README.ru.md)

Web control panel for the [mieru](https://github.com/enfein/mieru) proxy (`mita`).
A lightweight single-binary alternative to 3x-ui for one protocol: users, quotas, traffic,
TCP/UDP transports, subscriptions and Hiddify/Clash-compatible configurations.

> The panel does not use Xray and is not a 3x-ui fork. It manages the official `mita` daemon
> through its CLI and stores its own metadata (users, tokens, audit) in SQLite.

## Features

- **One-command installation** on Ubuntu 24.04+, Debian 12+, RHEL/Rocky 9+ (amd64/arm64): asks for the panel port and creates an HTTPS certificate (self-signed or Let’s Encrypt).
- **Automatic mieru (mita) install** during panel setup; one-click update and a weekly update check in the UI.
- **Users**: create, edit, enable/disable, delete, password generation, rolling quotas (days + GB),
  expiry date, `allowPrivateIP`/`allowLoopbackIP`, notes, subscription tokens.
- **Transports**: explicit TCP and UDP switches with independent port lists and a guard that
  prevents disabling both transports or leaving an enabled transport without ports.
- **Traffic**: 1/7/30-day usage from `mita get users`, quota status, 14-day trend chart.
- **Client configs**: Hiddify/sing-box JSON, mihomo/Clash Meta YAML, official `mieru://` (protobuf),
  `mierus://` (simple), `client.json`, QR codes and per-user subscriptions.
- **Server settings**: ports and ranges, listen address, MTU, DNS policy and static hosts,
  `userHintIsMandatory`, metrics interval, TCP idle timeout, traffic patterns, egress (SOCKS5 + rules).
- **Diagnostics**: mieru/systemd status, service-status check, NTP, BBR, listening ports, metrics, journal,
  audit log, reload/restart/stop/start and update result messages.
- **Outbounds**: ordered SOCKS5 egress proxies plus Direct/Block rules (mieru egress).
- **Web SSH terminal**: connect from the panel to another server; credentials stay in an encrypted browser vault.
- **PWA**: install the panel as an app from Chrome/Edge/Safari (requires HTTPS).
- **Security**: bcrypt admin password, sessions with CSRF, login rate limit, AES-256-GCM encryption
  of client passwords at rest, CSP, audit trail.
- **RU/EN** interface with a localized date picker, dark/light theme, online status, sticky save bar, BBR toggle, responsive layout, no CDN or external assets.

## Screenshots

| | |
|---|---|
| ![Dashboard](docs/screenshots/dashboard.png) | ![User](docs/screenshots/user-detail.png) |
| ![Server](docs/screenshots/server.png) | ![Settings, English](docs/screenshots/settings-en.png) |
| ![Users](docs/screenshots/users.png) | ![Mobile](docs/screenshots/mobile.png) |

## Install in one command

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh | sudo bash
```

With options (non-interactive):

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh \
  | sudo bash -s -- --port 2096
```

Already root:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh)
```

The installer downloads a release archive from this repository, verifies its SHA256,
installs `/usr/local/bin/noctra-ui`, creates `/etc/noctra-ui` (0700), writes a systemd unit,
starts the panel and prints the generated administrator credentials. The official `mita` package is installed automatically; the panel checks for mieru updates once a week.

| Option | Description |
|---|---|
| `--port N` | panel port (default `2096`, prompted interactively) |
| `--listen ADDR` | listen address (default `0.0.0.0`) |
| `--domain DOMAIN`, `--email EMAIL` | Let’s Encrypt certificate for a domain |
| `--self-signed`, `--letsencrypt`, `--no-tls` | certificate mode (prompted by default) |
| `--tls-cert PATH`, `--tls-key PATH` | serve the panel over HTTPS |
| `--panel-url URL` | public base URL used in subscription links |
| `--no-mita [--mita-version V]` | skip the automatic mieru server (`mita`) install |
| `--version V`, `--ref REF` | panel version / git ref to download |
| `--binary PATH` | install a local binary (offline) |
| `--dry-run` | download and verify the archive, then exit without installing |
| `--no-start`, `--force` | do not start the service / skip OS check |

After installation:

1. Open `http://SERVER_IP:2096` and sign in with the credentials printed by the installer
   (also stored in `/etc/noctra-ui/initial_admin.txt`).
2. Change the password when prompted.
3. Create the first user — mieru starts automatically.
4. Open the panel and mieru ports in your firewall/security group (`2096/tcp`, `42242/tcp`,
   `20200-20210/udp` by default).
5. Create users and import the Hiddify link or subscription URL.

Full instructions: [Installation](docs/en/installation.md) ·
[Configuration](docs/en/configuration.md) · [Clients](docs/en/clients.md).

## Uninstall

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash
```

Full cleanup, including panel data and mita:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash -s -- --all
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
| [Clients](docs/en/clients.md) | [Клиенты](docs/ru/clients.md) |
| [Subscriptions](docs/en/subscriptions.md) | [Подписки](docs/ru/subscriptions.md) |
| [Operations and security](docs/en/operations.md) | [Эксплуатация и безопасность](docs/ru/operations.md) |
| [Architecture](docs/en/architecture.md) | [Архитектура](docs/ru/architecture.md) |
| [Russia: blocking reality](docs/en/russia.md) | [Россия: блокировки](docs/ru/russia.md) |
| [Troubleshooting and FAQ](docs/en/troubleshooting.md) | [Диагностика и FAQ](docs/ru/troubleshooting.md) |

## Security in short

The administrator password is hashed with bcrypt. Sessions are HttpOnly/SameSite cookies with
per-session CSRF tokens and a login rate limit. Client passwords must be recoverable to build links,
so they are encrypted with AES-256-GCM using `/etc/noctra-ui/secret.key` (0600). Put the panel
behind HTTPS, restrict its port by IP/VPN, and back up `/etc/noctra-ui` together with the key.

## Status

Active development. Documentation and release binaries are published in this repository.

## License

MIT. mieru/mita is licensed under GPL-3.0 and installed as a separate package.

