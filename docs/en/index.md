# Noctra UI documentation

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
| **Noctra UI** | web panel, HTTP API, SQLite, scheduler |
| **mita** | official mieru server, listens on TCP/UDP ports |
| **mieru / Hiddify / Clash clients** | connect users to mita |

## Requirements

| Item | Minimum |
|---|---|
| OS | Ubuntu 24.04+, Debian 12+, RHEL/Rocky/Alma 9+ |
| Architecture | amd64 (x86_64) or arm64 (aarch64) |
| Access | root (the installer and mita need it) |
| RAM | 512 MB for the panel; 1 GB+ recommended with mita |
| Ports | panel port (2096/tcp) + mieru ports (42242/tcp, 20200-20210/udp by default) |

## Five-minute quick start

1. Install the panel (and optionally mita) as root:

   ```bash
   curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh \
     | sudo bash -s -- --with-mita
   ```

2. Open `http://SERVER_IP:2096`, sign in with the printed credentials and change the password.

3. Open the ports in your firewall/security group:

   ```bash
   ufw allow 2096/tcp
   ufw allow 42242/tcp
   ufw allow 20200:20210/udp
   ```

4. In **Server → Ports and transports**, enable TCP and/or UDP, set ports, apply.

5. Create a user in **Users**, open the user page and import the Hiddify link or subscription URL
   into your client.

## Documentation map

| Document | Contents |
|---|---|
| [Installation](installation.md) | one-command install, flags, TLS, firewall, update |
| [Uninstall](uninstall.md) | one-command removal, data and mita cleanup, verification |
| [Server and users](configuration.md) | transports, ports, MTU, DNS, traffic pattern, egress, users, quotas |
| [Clients](clients.md) | Hiddify, Karing/Clash, official mieru, links and import steps |
| [Subscriptions](subscriptions.md) | endpoints, formats, headers, tokens, expiry |
| [Operations and security](operations.md) | systemd, logs, diagnostics, backups, updates, hardening |
| [Architecture](architecture.md) | components, config sync, database schema, HTTP routes |
| [Russia: blocking reality](russia.md) | TCP freezing, IP blocks, practical recommendations |
| [Troubleshooting and FAQ](troubleshooting.md) | symptoms, commands, frequently asked questions |

## Conventions used in the docs

- `SERVER_IP` — public IPv4/IPv6 address of your server.
- `/etc/noctra-ui` — panel data directory (database, AES key, initial credentials).
- `noctra-ui` — systemd service of the panel; `mita` — systemd service of the proxy server.
- Commands assume a root shell unless stated otherwise.
- Hiddify ≤ 5.5.5 requires an IP (not a domain) in client configs.

## See also

- [Project README](../../README.md)
- [mieru documentation](https://github.com/enfein/mieru/tree/main/docs)
- [Hiddify](https://github.com/hiddify/hiddify-app)
