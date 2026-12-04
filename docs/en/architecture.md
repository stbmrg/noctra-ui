# Architecture

[Русский](../ru/architecture.md) · **English**

## Components

```
Browser
  │ HTTPS/HTTP
  ▼
Noctra UI (Go, single binary)
  ├─ SQLite  /etc/mieru-panel/panel.db
  ├─ AES key /etc/mieru-panel/secret.key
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
   - only ports of enabled transports.
3. The panel writes a temporary JSON file (0600) and runs `mita replace config`.
4. It compares the “network fingerprint” (ports, listen IP, MTU, DNS, advanced settings, traffic
   pattern, egress):
   - changed → `mita stop && mita start`;
   - users/logging only → `mita reload` (no connection drop).
5. If the proxy is not `RUNNING`, it calls `mita start`.

Validation happens on the panel side (ports, MTU, durations, traffic pattern, egress) and inside mita
(`ValidateFullServerConfig`). If mita is not installed, settings are saved but the apply step reports
the problem.

## Database schema

| Table | Purpose |
|---|---|
| `settings` | language, theme, public host, base URL, client defaults |
| `admins` | username, bcrypt hash, must-change flag |
| `users` | username, AES-GCM password, flags, quotas, expiry, subscription token |
| `server_config` | mita JSON configuration (single row) |
| `traffic` | 30-day traffic snapshots per user |
| `sessions` | token hash, CSRF token, IP/UA, expiry |
| `audit` | actions of the administrator and system |
| `login_attempts` | login rate limiting per IP |

## HTTP routes

| Method | Path | Access |
|---|---|---|
| GET/POST | `/login` | public |
| POST | `/logout` | session |
| GET | `/` | admin |
| GET/POST | `/users`, `/users/{id}`, `/users/{id}/{action}` | admin |
| GET/POST | `/server` | admin |
| GET/POST | `/diagnostics`, `/diagnostics/action`, `/diagnostics/install` | admin |
| GET/POST | `/settings`, `/settings/password` | admin |
| GET | `/sub/{token}` and `/sub/{token}/{hiddify,clash,json,links}` | user token |
| GET | `/api/overview`, `/api/traffic`, `/api/users/{id}/links`, `/api/jobs/{id}` | admin |
| GET | `/healthz` | public |

## Background jobs

Every 5 minutes the panel:

- snapshots traffic (`mita get users` → `traffic` table) and prunes entries older than 31 days;
- disables expired users and applies the configuration when needed;
- skips mita calls when the binary is absent.

## Security model

- admin password: bcrypt cost 12, forced change on first login;
- sessions: 32-byte random token, SHA-256 stored, 12-hour expiry;
- CSRF: per-session token in forms and `X-CSRF-Token` for API calls;
- client passwords: AES-256-GCM with a 32-byte key file (0600), because mita stores only hashes and
  links must be regenerable;
- login rate limit: 10 attempts per IP per 15 minutes;
- CSP: own scripts/styles only, images `self`/`data:` (QR);
- systemd: `PrivateTmp`, `ProtectHome`, root (required for package installation and the mita socket).

## Build, test, run

```bash
go build ./...
go test ./...
go vet ./...

# local UI without mita
go run ./cmd/mieru-panel --demo --addr 127.0.0.1:2096 --data-dir ./data
```

Demo mode replaces mita with a mock and does not touch the system. Release binaries are built with:

```bash
make build-linux   # build/mieru-panel-linux-amd64, -arm64
```

The installer downloads `dist/v<version>/mieru-panel-linux-<arch>.tar.gz` and verifies its SHA256.

## Limitations and roadmap

- one mita server per panel;
- no billing/payments/Telegram bot;
- no multi-user panel roles (single administrator);
- traffic pattern is server-side only in generated links.

## Related

- [Operations](operations.md)
- [Configuration](configuration.md)
