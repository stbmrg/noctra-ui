# Noctra UI 1.2.0 documentation

[Русский](../ru/index.md) · **English**

Noctra UI is a web control panel for the [mieru](https://github.com/enfein/mieru) proxy.
It manages the official server daemon `mita`, generates client configurations and subscriptions,
and keeps users, quotas and audit data in SQLite.

```
Browser → Noctra UI → mita daemon (TCP/UDP) → Internet
                    └→ SQLite (users, settings, audit)
```

## Components

| Component | Role |
|---|---|
| **Noctra UI** | web panel, HTTP API, SQLite scheduler; built-in PWA, SSH terminal and network checks |
| **mita** | official mieru server, listens on TCP/UDP ports |
| **noctra-node** | optional remote-node agent: user sync and status over HTTPS |
| **mieru / Hiddify / Clash clients** | connect users to mita |
| **connections** | optional SOCKS5 proxies, outbound rules (Direct/Block/Via cascade) and an A → B cascade |

The panel is a single Go binary with embedded templates and static files; managed nodes use a small
separate `noctra-node` agent. The source is open in the
[repository](https://github.com/stbmrg/noctra-ui).

## Requirements

| Item | Minimum |
|---|---|
| OS | Ubuntu 24.04+, Debian 12+, RHEL/Rocky/Alma 9+ |
| Architecture | amd64 (x86_64) or arm64 (aarch64) |
| Access | root (the installer and mita need it) |
| RAM | 512 MB for the panel; 1 GB+ recommended with mita |
| Ports | panel port (2096/tcp) + mieru ports (by default the installer picks a random free TCP port and UDP range; both can be set manually); managed nodes also need a private agent port (chosen at init) |

## Capabilities and limitations (1.2.0)

| Capability | Status | Note |
|---|---|---|
| Users, quotas, Hiddify/Clash subscriptions, TCP/UDP | ✅ | core panel features |
| Managed nodes: agent, per-node passwords, revisions | ✅ | 15-minute health, “not delivered” badge |
| Commit-confirm and a test node for rollouts | ✅ | 10-minute window, automatic rollback |
| One subscription across several servers | ✅ | Clash/mihomo AUTO, Hiddify urltest; client.json — manual switching |
| Cascade A → B | ✅ | the user on B is created manually; the panel does not manage B |
| “Russia direct” mode | ✅ | Clash/mihomo only |
| Backups, updates, diagnostics | ✅ | What's new shows the offered version's changelog |
| Telegram bot: notifications, `/start` and admin commands | ✅ | private-chat allowlist; confirmations and audit |
| Subscription guard by unique IPs | ✅ | hashed IPs, notify/suspend, automatic restore |
| Global unique-IP limit (nftables) | ✅ | off by default, confirmation required to enable |
| Per-user concurrent IP/session limit | ❌ | mieru 3.40 does not expose user↔IP |
| Scanner Shield: traps and scanner bans | ✅ | 15–30 random ports per install, monitor by default |
| Client traffic pattern and the TSPU (16 KB) preset | ✅ | Clash/mihomo and official mieru; extended fragmentation and the TSPU preset with FIRST_WRITE require mieru 3.41.0+; Hiddify/sing-box does not support patterns |
| Transport selection in subscriptions | ✅ | `?transport=udp` or `?transport=tcp` |
| Cloudflare WARP exit | ✅ | mita traffic only; requires systemd-networkd, WireGuard and setpriv; exit IP check |
| CLI: status/doctor, show, users | ✅ | JSON and exit codes, OSC52, `--dry-run`, single-instance lock |
| Prometheus `/metrics` and the Zabbix template | ✅ | token; local `--local-addr` listener without a token |
| Cluster-wide quota | ❌ | quotas and traffic are counted per server |
| Panel high availability (HA) | ❌ | single instance, SQLite |
| Egress and cascade sync to nodes | ❌ | configured on the panel |
| mita updates on nodes from the panel | ❌ | update on the server manually |
| Public REST API | ❌ | web sessions, `/metrics` and service endpoints only |

See the Nodes, Subscriptions and Cascades sections for details.

## Five-minute quick start

1. Install Noctra UI (mita is installed automatically):

   ```bash
   curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh \
     | sudo bash -s --
   ```

2. Open the HTTPS URL printed by the installer (for a self-signed certificate, confirm the browser warning), sign in with the printed credentials and change the password.

3. Open the ports in your firewall/security group:

   ```bash
   ufw allow 2096/tcp
   ufw allow 42242/tcp
   ufw allow 20200:20210/udp
   ```

4. In **Server → Ports and transports**, enable TCP and/or UDP, set ports, apply.

5. Create a user in **Users**, open the user page and import the Hiddify link or subscription URL
   into your client.

6. For extra managed servers install the agent and add a node under **Nodes** — see
   [Managed nodes](nodes.md).
| [Telegram bot](telegram.md) | admin notifications and /start for users |

## Source and releases

The panel source, templates, static files and installer live in the public repository. There are no
prebuilt binaries in `dist/`: GitHub Actions builds amd64/arm64 archives for every `v*` tag and attaches
them to the Release Assets. Build it yourself with:

```bash
git clone https://github.com/stbmrg/noctra-ui.git
cd noctra-ui
go build ./cmd/noctra-ui ./cmd/noctra-node
go test ./...
```

## Documentation map

| Document | Contents |
|---|---|
| [Installation](installation.md) | one-command install, flags, TLS, firewall, update |
| [Uninstall](uninstall.md) | one-command removal, data and mita cleanup, verification |
| [Server and users](configuration.md) | transports, ports, MTU, DNS, traffic pattern, SOCKS5 connections, users, quotas |
| [WARP](exit.md) | direct mode and Cloudflare WARP: which address websites see, exit IP checks |
| [CLI](cli.md) | status/doctor with JSON and exit codes, show + OSC52, user management, --dry-run and locking |
| [Server cascade](cascades.md) | entry A → exit B through a local mieru connector, routes, rule priority, Via cascade action and FAQ |
| [Managed nodes](nodes.md) | `noctra-node` agent, HTTPS + pinning, per-node passwords, user sync, revoke and diagnostics |
| [Bulk operations](users-bulk.md) | tags, CSV/JSON import/export, bulk changes |
| [Configuration history](config-history.md) | snapshots, diff and rollback of mita settings |
| [Monitoring](monitoring.md) | Prometheus, Zabbix, `/metrics` and token |
| [Clients](clients.md) | Hiddify, Karing/Clash, official mieru, links and import steps, QR |
| [Subscriptions](subscriptions.md) | endpoints, formats, headers, tokens, expiry |
| [IP limits](guard.md) | subscription guard, global nftables limit, notifications, limitations |
| [Scanner Shield](shield.md) | per-install random traps, scanner detection and bans |
| [Operations and security](operations.md) | systemd, logs, diagnostics, network checks, terminal, PWA, hardening |
| [Backups](backups.md) | manual and scheduled copies, password, restore, moving to a new server |
| [Updates](updates.md) | panel and mieru update center, stable versions, release notes, auto-update and rollback |
| [Architecture](architecture.md) | components, config sync, database schema, HTTP routes |
| [Russia: blocking reality](russia.md) | TCP freezing, IP blocks, practical recommendations |
| [Troubleshooting and FAQ](troubleshooting.md) | symptoms, commands, checks, frequently asked questions |

## Conventions used in the docs

- `SERVER_IP` — public IPv4/IPv6 address of your server.
- `/etc/noctra-ui` — panel data directory (database, AES key, initial credentials).
- `noctra-ui` — systemd service of the panel; `mita` — systemd service of the proxy server.
- Commands assume a root shell unless stated otherwise.
- Hiddify ≤ 5.5.5 requires an IP (not a domain) in client configs.

## See also

- [Project README](../../README.en.md)
- [Changelog](../../CHANGELOG.md)
- [mieru documentation](https://github.com/enfein/mieru/tree/main/docs)
- [Hiddify](https://github.com/hiddify/hiddify-app)
