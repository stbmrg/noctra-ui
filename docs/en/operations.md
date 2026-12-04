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

## Logs

- Panel: `journalctl -u noctra-ui -e` (login, apply errors, jobs).
- mita: `journalctl -u mita -e` or **Diagnostics → mita journal** (last 200 lines).
- Audit: **Settings → Audit log** / **Diagnostics** (logins, user changes, config updates, installs).
- Subscription/HTTP access is not logged by default; use a reverse proxy for access logs.

## Diagnostics checklist

Open **Diagnostics** and verify:

1. **Status** — `RUNNING`, mita installed, systemd `active`.
2. **NTP** — `yes`; mieru keys depend on time (±4 minutes).
3. **BBR** — `bbr` for better throughput on lossy networks.
4. **Ports** — configured mieru ports are listening (`ss -tlnp`, `ss -ulpn`).
5. **Connections** — active sessions appear when clients connect.
6. **Metrics** — `CurrEstablished > 0`, `FailedDirectDecrypt = 0`.
7. **Warnings** — the dashboard lists missing transports, private public-host, disabled user hint, etc.

## Backup

Everything needed to restore the panel is in `/etc/noctra-ui`:

| File | Contents |
|---|---|
| `panel.db` | users, settings, sessions, audit, traffic history |
| `secret.key` | AES-256-GCM key for client passwords |
| `initial_admin.txt` | first-run credentials (delete after changing the password) |

```bash
tar czf /root/noctra-backup-$(date +%F).tgz /etc/noctra-ui
```

Also export the effective mita configuration for reference:

```bash
mita describe config > /root/mita-config-$(date +%F).json
```

Keep backups outside the server. Without `secret.key`, client passwords cannot be decrypted and links
must be regenerated.

## Restore

1. Install the same or a newer panel version.
2. Stop the panel: `systemctl stop noctra-ui`.
3. Restore the archive:

   ```bash
   tar xzf noctra-backup-YYYY-MM-DD.tgz -C /
   chmod 700 /etc/noctra-ui
   chmod 600 /etc/noctra-ui/secret.key /etc/noctra-ui/panel.db
   ```

4. Start the panel and press **Save and apply** on the Server page.
5. Verify users, links and traffic.

Test the restore procedure on a spare machine — a backup is only useful if it restores.

## Update

**Panel** — re-run the installer. It replaces the binary and unit, keeps `/etc/noctra-ui` and
restarts the service:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh | sudo bash
```

**mieru (mita)** is installed by the panel installer. Update it via **Diagnostics → Update mieru** (latest by default) or install the official package manually.
After a mita upgrade, open **Server** and apply once.

Rollback: keep the previous binary (`/usr/local/bin/noctra-ui.bak`) and reinstall it, or pass
`--version` with an older version.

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
curl -fsS http://127.0.0.1:2096/healthz   # ok
systemctl is-active noctra-ui mita
ss -tlnp | grep -E '2096|42242'
free -m; df -h /
```

Use an external uptime checker against `/healthz` and a TCP check against a mieru port. The panel has
no Prometheus endpoint; mita metrics are available via **Diagnostics**.

## Time and congestion control

mieru derives keys from the current time; client and server must agree within 4 minutes.

```bash
timedatectl set-ntp true
timedatectl status
sysctl -w net.ipv4.tcp_congestion_control=bbr   # persist in /etc/sysctl.d/
```

## Housekeeping

- The traffic table keeps 31 days; audit entries are kept indefinitely (clear old rows manually if
  needed).
- Sessions expire after 12 hours; expired rows are removed on login.
- `mita` metrics live in `/var/lib/mita/metrics.pb` and survive restarts.
- Do not edit `panel.db` while the panel is running.

## Disaster recovery

| Loss | Recovery |
|---|---|
| panel binary/unit | reinstall with the installer |
| `panel.db` | restore from backup; otherwise recreate users |
| `secret.key` | client passwords cannot be decrypted; reset passwords and regenerate links |
| mita config | apply from the panel; `mita describe config` backup can be inspected |
| server IP blocked | move to another AS and update DNS/public host |

See [Troubleshooting](troubleshooting.md) for symptoms and commands.
