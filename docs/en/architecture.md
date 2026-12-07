# Architecture

[Русский](../ru/architecture.md) · **English**

## Components

```
Browser
  │ HTTPS/HTTP
  ▼
Noctra UI (Go, single binary)
  ├─ SQLite  /etc/noctra-ui/panel.db
  ├─ AES key /etc/noctra-ui/secret.key
  └─ exec mita CLI ──► mita daemon (UDS /var/run/mita/mita.sock) ──► TCP/UDP ports
```

| Component | Role |
|---|---|
| panel | HTTP server, UI, API, scheduler, SQLite |
| mita | official mieru server, owns the proxy ports |
| clients | Hiddify, Clash-family, official mieru |

## Configuration sync

1. Changes are stored in SQLite (`server_config`, `users`).
2. `buildConfig` renders a complete mita `ServerConfig`:
   - network settings from `server_config`;
   - active (enabled, non-expired) users with decrypted passwords and quotas;
   - only ports of enabled transports;
   - managed cascade egress (a local SOCKS5 on `127.0.0.1` and a rule at the end of the list).
3. The panel writes a temporary JSON file (0600) and runs `mita replace config`.
4. It compares the “network fingerprint” (ports, listen IP, MTU, DNS, advanced settings, traffic
   pattern, outbounds):
   - changed → `mita stop && mita start`;
   - users/logging only → `mita reload` (no connection drop).
5. If the proxy is not `RUNNING`, it calls `mita start`. The UI displays this as **RUNNING/РАБОТАЕТ**.

Validation happens on the panel side (ports, MTU, durations, traffic pattern, outbounds) and inside mita
(`ValidateFullServerConfig`). If mita is not installed, settings are saved but the apply step reports
the problem.

## Database schema

| Table | Purpose |
|---|---|
| `settings` | language, theme, public host, base URL, client defaults and backup settings |
| `admins` | username, bcrypt hash, must-change flag |
| `users` | username, AES-GCM password, tags, flags, quotas, expiry, subscription token |
| `server_config` | mita JSON configuration (single row) |
| `cascades` | A → B cascades: encrypted link, local ports, route, status |
| `endpoints` | static additional subscription addresses |
| `nodes` | managed nodes: agent URL, token, public address, network settings, status |
| `node_users` | separate per-node user passwords |
| `node_access` | selected users for the selected-users mode |
| `node_enrollments` | one-time node enrollment codes: SHA-256, expiry, used timestamp |
| `config_versions` | mita configuration history and diff |
| `traffic` | 30-day traffic snapshots per user |
| `sessions` | token hash, CSRF token, IP/UA, expiry |
| `audit` | actions of the administrator and system |
| `sub_access` | hashed IPs that fetched subscriptions (7-day retention) |
| `guard_state` | IP-limit suspensions: deadline, original user state |
| `login_attempts` | login rate limiting per IP |

## HTTP routes

| Method | Path | Access |
|---|---|---|
| GET/POST | `/login` | public |
| POST | `/logout` | session |
| GET | `/` | admin |
| GET/POST | `/users`, `/users/{id}`, `/users/{id}/{action}` | admin |
| POST | `/users/bulk`, `/users/import`, `/users/export` | admin |
| GET/POST | `/server` | admin |
| GET | `/server/history`, `/server/history/{id}` | admin |
| POST | `/server/history/{id}/rollback` | admin |
| GET/POST | `/nodes` | admin |
| POST | `/nodes/{id}/{test,sync,revoke,toggle,delete}` | admin |
| POST | `/api/node/enroll` | one-time code + rate limit |
| GET/POST | `/outbounds` | admin |
| POST | `/outbounds/cascade`, `/outbounds/cascade/{toggle,delete,test}` | admin |
| GET | `/terminal`, `/terminal/ws` | admin + Origin/WebSocket |
| GET/POST | `/diagnostics`, `/diagnostics/action` | admin |
| GET | `/updates` | admin |
| POST | `/updates/check`, `/updates/check/mieru`, `/updates/install`, `/updates/mieru` | admin |
| GET | `/updates/status`, `/updates/whats-new` | admin |
| GET/POST | `/settings`, `/settings/password` | admin |
| POST | `/settings/monitoring`, `/settings/monitoring/token`, `/settings/updates` | admin |
| GET | `/metrics`, `/api/monitoring` | monitoring token |
| GET/POST | `/backups`, `/backups/create`, `/backups/delete`, `/backups/settings`, `/backups/password`, `/backups/restore` | admin |
| GET | `/backups/download/{kind}/{name}` | admin |
| GET | `/lang/{ru,en}`, `/theme/{dark,light}` | session/public switcher |
| GET | `/manifest.webmanifest`, `/sw.js`, `/static/*` | public |
| GET | `/sub/{token}` and `/sub/{token}/{hiddify,clash,json,links}` | user token |
| GET | `/api/overview`, `/api/traffic`, `/api/users/{id}/links`, `/api/jobs/{id}` | admin |
| GET | `/healthz` | public |

## Connections, terminal and PWA

- **Connections** is a dedicated page; SOCKS5 proxies and rules are stored in `server_config` as the
  `egress` structure, but the UI edits them as fields instead of raw JSON. Saving validates proxy
  names and rule order before applying the mita configuration. Rule names and the disabled flag are
  panel metadata; they are stripped before the config is sent to mita, and disabled rules are omitted.
- **Cascades** use the separate `cascades` table and a local mieru client. The panel creates
  `noctra-cascade@<id>.service`, generates a config with SOCKS5 on `127.0.0.1`, and appends managed
  egress after user rules (except in Only via rules mode). The `CASCADE` rule action is panel metadata:
  it becomes `PROXY cascade-<id>` when the config is built. Only one cascade can be active at a time.
- **Terminal** uses the `/terminal/ws` WebSocket; the panel opens the SSH connection and relays the PTY
  stream to xterm.js. Passwords/keys are not stored on the server; the browser vault is encrypted with
  a key issued by the panel. Host keys use TOFU.
- **PWA** files (`manifest.webmanifest`, `sw.js`, icons) are embedded in the binary. The service worker
  caches `/static/*` and the manifest only; authenticated HTML and API responses are never cached.
  Installation requires HTTPS.
- **Backups** are AES-256-GCM-encrypted `.ncbak` archives (key derived from the password with scrypt)
  stored in `/var/backups/noctra-ui/{manual,scheduled,pre-update}`. Each contains `panel.db` without
  traffic, audit, sessions or login attempts, plus `secret.key` and a SHA256 `manifest.json`. TLS
  certificates are excluded. Restore replaces the database and key, restarts the service and applies
  the mita config; current TLS and panel URL are handled separately.

## Background jobs

Every 5 minutes the panel:

- snapshots traffic (`mita get users` → `traffic` table) and prunes entries older than 31 days;
- disables expired users and applies the configuration when needed;
- synchronises users and network settings with enabled managed nodes and refreshes their health;
  nodes without a recent check are excluded from new subscriptions;
- runs scheduled backups after 04:00 (daily / 72 hours / weekly / monthly) and keeps the last 3 copies;
  a separate copy is made before a panel update;
- applies the mita configuration after a backup restore;
- skips mita calls when the binary is absent.

Separately, opening the dashboard and the **Updates** section checks for panel and mieru releases
(15-minute cache). The version cards use these results; installation is started only from the
corresponding dialog in the Updates section.

## Security model

- admin password: bcrypt cost 12, forced change on first login;
- sessions: 32-byte random token, SHA-256 stored, 12-hour expiry;
- CSRF: per-session token in forms and `X-CSRF-Token` for API calls;
- client passwords: AES-256-GCM with a 32-byte key file (0600), because mita stores only hashes and
  links must be regenerable;
- backups: password-based AES-256-GCM archives; `secret.key` is included only inside the encrypted
  archive, TLS private keys are never included;
- login rate limit: 10 attempts per IP per 15 minutes;
- node agent: per-node token, SHA256 pinning, IP/CIDR allowlist and per-node user passwords;
- CSP: own scripts/styles only, images `self`/`data:` (QR);
- systemd: `PrivateTmp`, `ProtectHome`, root (required for package installation and the mita socket).

## Build, test, run

```bash
go build ./...
go test ./...
go vet ./...

# local UI without mita
go run ./cmd/noctra-ui --demo --addr 127.0.0.1:2096 --data-dir ./data
```

Demo mode replaces mita with a mock and does not touch the system. Local build:

```bash
make build-linux   # noctra-ui and noctra-node for amd64/arm64
```

Releases are built by GitHub Actions for each `v*` tag: the workflow runs `go vet`/`go test`, builds
amd64/arm64 archives and attaches them to Release Assets. The installer downloads the archive from
Release Assets and verifies SHA256; prebuilt binaries are no longer stored in `dist/`.

## Limitations and roadmap

- the panel manages a local mita instance and remote nodes through the `noctra-node` agent; static
  endpoints without an agent are only subscription addresses;
- there is no full HA control plane with a shared database and panel replication;
- no billing/payments/Telegram bot;
- no multi-user panel roles (single administrator);
- traffic pattern is server-side only in generated links.

## Related

- [Operations](operations.md)
- [Configuration](configuration.md)
