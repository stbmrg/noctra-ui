# Operations and security

[Русский](../ru/operations.md) · **English**

## Services

| Unit | Role |
|---|---|
| `noctra-ui` | the panel (HTTP/HTTPS, SQLite, scheduler) |
| `mita` | the mieru proxy server |

```bash
systemctl status noctra-ui mita
systemctl restart noctra-ui
systemctl restart mita
journalctl -u noctra-ui -f
journalctl -u mita -f
```

The panel runs as root because it installs packages and talks to mita's Unix socket.

## Dashboard

The dashboard shows a server overview: CPU and per-core, memory and swap, disk and I/O, network,
TCP/UDP sockets, uptime, load and processes. Charts refresh every 5 seconds, and the in-memory system
history covers the last hour. The users table and recent events live in **Users** and **Diagnostics**.
In Diagnostics the ports and recent events are collapsible, and **Open netstat** runs
`netstat -tulpn` (falling back to `ss -tulpn` when netstat is unavailable).
The header on every page has an **Updates** button that opens the updates section and glows when a
panel or mieru update is available.

## Logs

- Panel: `journalctl -u noctra-ui -e` (login, apply errors, jobs).
- mita: `journalctl -u mita -e` or **Diagnostics → mita journal** (last 200 lines).
- Audit: **Settings → Audit log** / **Diagnostics** (logins, user changes, config updates, installs).
- Subscription/HTTP access is not logged by default; use a reverse proxy for access logs.

## Diagnostics checklist

Open **Diagnostics** and verify:

1. **Status** — the UI shows **РАБОТАЕТ / RUNNING** and mita is installed.
2. **systemd unit** — **active**; this is the systemd process that keeps mita running.
3. **NTP** — **synchronised**; mieru keys depend on time (±4 minutes). `no data` means
   `timedatectl`/timesyncd is unavailable.
4. **TCP congestion control** — `cubic` or `bbr`. BBR is enabled in **Settings → Network and
   acceleration**; the old BBR dashboard warning was removed.
5. **Ports** — configured mieru ports are listening (`ss -tlnp`, `ss -ulpn`).
6. **Sessions** — active client connections appear here.
7. **Metrics** — `CurrEstablished > 0`, `FailedDirectDecrypt = 0`.
8. **Service status** — click **Check service status** for the full `systemctl status mita` output;
   the card should no longer show `n/a`.

If mieru is installed but there are no active users, the **dashboard** shows the same banner as
Diagnostics: “Create your first user — the proxy starts automatically”. The **New user** button opens
the Users page.

### Network checks

The **Checks** card on the right side of Diagnostics provides:

| Check | What it does | How to read it |
|---|---|---|
| Ping | four ICMP requests to a domain/IP | no reply is not always a failure; ICMP may be blocked |
| TCP port | opens a TCP connection, similar to telnet | shows whether the connection succeeds and how long it takes |
| Traceroute | builds the route to the target | shows where connectivity is lost; may take up to 25 seconds |

Checks run **from the panel server**. Traceroute uses `traceroute`, then `mtr` or `tracepath` as a
fallback. Use the output when opening a ticket or debugging a route.

## SSH terminal

**Terminal** opens an SSH session to another server through the panel. It is useful when the target is
not reachable from your device but is reachable from the panel.

- Password and private-key authentication are supported.
- Passwords and keys are not stored on the server; they live in an encrypted browser vault.
- Host keys use TOFU: the first key is remembered and a changed key blocks the connection.
- The terminal WebSocket requires an authenticated session and validates the Origin.

Do not use the terminal in a shared browser: saved connections are available in its vault.

## PWA

Install the panel as an app (Chrome/Edge/Safari) over HTTPS:

1. Open the panel over HTTPS and accept the self-signed certificate warning.
2. Click the install button in the top bar or use the browser menu.
3. On iPhone Safari: **Share → Add to Home Screen**.

The service worker caches static assets only; authenticated pages and API responses are not cached.
Hard-refresh after updating the panel.

## Backup

The **Backups** section provides manual copies, a schedule (daily / 72 hours / weekly / monthly after
04:00), 3 automatic copies and a separate pre-update copy. Archives are password-encrypted, stored in
`/var/backups/noctra-ui` and contain `panel.db` (users, settings, outbounds) and `secret.key`. TLS
certificates, sessions, audit and traffic history are excluded.

See [Backups](backups.md) for details.

A full manual archive is still available as an emergency fallback:

```bash
systemctl stop noctra-ui
tar czf /root/noctra-backup-$(date +%F).tgz /etc/noctra-ui
systemctl start noctra-ui
```

Without `secret.key`, client passwords and the administrator password in the menu cannot be
decrypted. Keep backups off the server.

## Restore

1. Install the same or a newer panel version.
2. Open **Backups → Restore**, upload the `.ncbak`, enter the password and keep **Use the current
   panel URL** checked when needed.
3. The panel restarts; TLS certificates are not changed and the mita configuration is applied
   automatically.

The `sudo noctra-ui → Backups` SSH menu can restore a server-side file and shows paths for `scp`.
After moving to a new IP, the certificate is issued/renewed for the new address separately.


## Update

Panel and mieru updates live in the **Updates** section (sidebar or the version card link on the
dashboard). When signing in, the panel checks both components automatically, at most once every
15 minutes.

- **Panel:** choose the stable/beta channel and click **Check for updates**; when a version is
  available, click **Update**. The panel downloads the Release Asset, verifies SHA256, creates a
  pre-update backup and restarts the service. After `/healthz` passes, the page reloads.
- **mieru:** stable releases only. In the check dialog, choose the latest or an older version; the
  install button is enabled only when it differs from the installed one. This supports both updates
  and rollbacks.
- **Auto-update:** separate schedules for the panel and mieru, server local time and a pre-update
  backup for the panel. Settings are at the bottom of the Updates section.

See [Updates](updates.md) for details. If an update cannot be installed, re-run the installer — it
replaces the binary and unit, keeps `/etc/noctra-ui` and restarts the service:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh | sudo bash
```

To roll back the panel, keep the previous binary (`/usr/local/bin/noctra-ui.bak`) and restore it, or
install an older version with the installer and `--version`.

## Security hardening

1. **HTTPS** — use `--tls-cert/--tls-key` or a reverse proxy; never expose the panel over plain HTTP
   to the internet.
2. **Restrict the panel port** — allow only your IP/VPN in the firewall/security group.
3. **Strong admin password** — the panel forces a change on first login; use a password manager.
4. **Protect data** — `/etc/noctra-ui` is 0700; `secret.key` and `panel.db` are 0600.
5. **Rotate tokens** — after losing a device, rotate the user's subscription token and password.
6. **Audit** — review the audit log after suspicious activity.
7. **Deploy keys** — the maintainer's local `.deploy/` keys are gitignored; rotate them in GitHub
   settings if a laptop is lost.
8. **Updates** — keep the panel, mita and the OS updated.

What the panel already does:

- bcrypt (cost 12) for the admin password;
- HttpOnly/SameSite=Lax session cookies, Secure when TLS is detected;
- CSRF token per session, checked on every POST;
- login rate limit: 10 attempts per IP per 15 minutes;
- AES-256-GCM encryption of client passwords at rest;
- CSP without external scripts, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`;
- audit log of logins, user changes, config applies and mita installs.

## Monitoring

```bash
curl -fsS https://127.0.0.1:2096/healthz   # trusted certificate
# for self-signed: curl -kfsS https://127.0.0.1:2096/healthz
systemctl is-active noctra-ui mita
ss -tlnp | grep -E '2096|42242'
free -m; df -h /
```

Use an external uptime checker against `/healthz` and a TCP check against a mieru port. Prometheus
`/metrics` and JSON `/api/monitoring` are enabled in monitoring settings and protected by a token;
they answer 403 while monitoring is off. For local-only access use `--local-addr` (loopback); mita
metrics are available via **Diagnostics**.

## Time and congestion control

mieru derives keys from the current time; client and server must agree within 4 minutes.

```bash
timedatectl set-ntp true
timedatectl status
sysctl net.ipv4.tcp_congestion_control
```

Enable BBR in **Settings → Network and acceleration**. The panel checks kernel support first and
persists the setting in `/etc/sysctl.d/99-noctra-bbr.conf`; if the module is unavailable, it refuses the
change. `cubic` is the safe default; `bbr` usually performs better on lossy networks.

## Housekeeping

- The traffic table keeps 31 days; audit entries are kept indefinitely (clear old rows manually if
  needed).
- Sessions expire after 12 hours; expired rows are removed on login.
- `mita` metrics live in `/var/lib/mita/metrics.pb` and survive restarts.
- Do not edit `panel.db` while the panel is running.

## Disaster recovery

| Loss | Recovery |
|---|---|
| panel binary/unit | **Reinstall panel** in `sudo noctra-ui` (creates a backup first) or the installer |
| `panel.db` | restore from backup; otherwise recreate users |
| `secret.key` | client passwords cannot be decrypted; reset passwords and regenerate links |
| mita config | apply from the panel; `mita describe config` backup can be inspected |
| server IP blocked | move to another AS and update DNS/public host |

See [Troubleshooting](troubleshooting.md) for symptoms and commands.


## Data retention

- traffic history — 31 days (older points are pruned automatically);
- audit log — 180 days;
- failed login attempts — 24 hours;
- finished background jobs (update and rollout logs) — 1 hour in memory.
