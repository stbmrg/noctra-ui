# Troubleshooting and FAQ

[Русский](../ru/troubleshooting.md) · **English**

## Panel does not start

```bash
systemctl status mieru-panel
journalctl -u mieru-panel -n 100 --no-pager
```

| Cause | Fix |
|---|---|
| port is already in use | `ss -tlnp | grep 2096`; change `--port` and reinstall |
| data directory permissions | `chown root:root /etc/mieru-panel && chmod 700 /etc/mieru-panel` |
| TLS files missing/invalid | check `--tls-cert/--tls-key`, PEM format, readable by root |
| binary is not executable | `chmod +x /usr/local/bin/mieru-panel` |
| unit was not reloaded | `systemctl daemon-reload && systemctl restart mieru-panel` |

`/healthz` must return `ok`.

## Cannot sign in

- Credentials are printed by the installer and stored in `/etc/mieru-panel/initial_admin.txt`.
- After 10 failed attempts from one IP, login is blocked for 15 minutes.
- The first login requires changing the password; other pages redirect to **Settings**.
- If the password is lost and no other admin exists, stop the panel and remove the `admins` rows from
  `panel.db` (SQLite), then restart — a new password is generated. This deletes admin accounts only,
  not users.

## mita is not installed or inactive

```bash
mita version
systemctl status mita
```

Install it from **Diagnostics → Install mita** (or `--with-mita` during installation). If the service is
inactive, check `journalctl -u mita -e` and the configuration errors reported by the panel.

## Port 42242 is busy

Another mita/Hiddify instance already listens on the port:

```bash
ss -tlnp | grep 42242
```

Stop the conflicting service or choose another port in **Server → Ports and transports**. The panel
writes a new configuration and restarts mita.

## Client connects but nothing loads

| Check | Command / place |
|---|---|
| ports open externally | cloud security group + `ufw status` |
| client uses the same port/protocol | compare the user page with `mita describe config` |
| time skew ≤ 4 minutes | `timedatectl status` on both sides |
| wrong password | rotate the user password and re-import |
| MTU mismatch | set 1280 on client and server, test again |
| mita is running | **Diagnostics → status** |
| egress rules | an incorrect `REJECT` rule in egress can block destinations |

## Slow connection

1. Enable BBR on the server (`sysctl net.ipv4.tcp_congestion_control`).
2. Try MTU 1280 for UDP.
3. Lower multiplexing (`MULTIPLEXING_LOW`) if the server CPU is saturated.
4. Test TCP and UDP separately — TCP may be frozen in your AS while UDP works.
5. Check `top`, `free -m`, and mita metrics.

## Connection drops after a while

- **TCP idle timeout** in advanced settings closes idle sessions; increase or clear it.
- Network freezing (see [Russia](russia.md)) drops long TCP connections — use UDP.
- Server or mita restart closes sessions; check `journalctl`.
- Multiple ports help if a single port is filtered.

## Subscription returns 403 / 404

| Code | Meaning | Fix |
|---|---|---|
| 403 | user disabled or expired | enable the user or extend the date |
| 404 | token rotated/unknown | copy the new URL from the user page |
| 200 but no proxies | wrong endpoint | use `/hiddify` or `/clash`, not the HTML page |

## Hiddify import problems

- Update Hiddify; mieru support depends on the app version.
- For Hiddify ≤ 5.5.5 set an IP in **Settings → Public host**.
- Use the subscription URL (`/sub/<token>/hiddify`) rather than a manually edited JSON.
- If the profile is added but does not connect, check the server ports and `mita get connections`.

## Config apply fails

The panel shows validation errors above the form. Common causes:

- a transport enabled without ports, or both transports disabled;
- a port outside `1025–65535` or an invalid range;
- MTU outside `1280–1400`;
- duration not in the `30s`, `5m`, `1h30m` format;
- invalid `egress` JSON, unknown proxy names, or `PROXY` without `proxyNames`;
- mita rejected the configuration — see the error text and `journalctl -u mita`.

## HTTPS / reverse proxy

- Set `--panel-url https://panel.example.com` so subscription links use HTTPS.
- The proxy must send `X-Forwarded-Proto: https`, otherwise cookies are not marked Secure.
- Listen on `127.0.0.1` behind the proxy and keep the panel port closed externally.
- WebSocket is not required.

## Password and data recovery

| Situation | Result |
|---|---|
| admin password lost | recreate the admin (see above) |
| client password lost | rotate it on the user page and re-import the subscription |
| `secret.key` lost | client passwords cannot be decrypted; rotate them |
| `panel.db` lost | restore a backup; otherwise recreate users |
| mita counters lost | `/var/lib/mita/metrics.pb` is independent of the panel |

## Collect diagnostics

```bash
systemctl status mieru-panel mita
journalctl -u mieru-panel -n 200 --no-pager
journalctl -u mita -n 200 --no-pager
ss -tlnp; ss -ulpn
mita describe config
mita get users
mita get connections
```

Remove secrets (passwords, tokens, public IPs) before sharing logs.

## FAQ

**Does the panel support VLESS/Reality/Shadowsocks?**
No, it manages mieru only.

**Can I manage several servers from one panel?**
No, one panel manages one mita instance.

**Where are client passwords stored?**
Encrypted with AES-256-GCM in `panel.db`; mita itself stores only hashes.

**Can I use a domain instead of an IP?**
Yes, except for Hiddify ≤ 5.5.5, which needs an IP in mieru profiles.

**Does the panel change my firewall?**
No. Open ports manually.

**How do I update?**
Re-run `install.sh`; data in `/etc/mieru-panel` is preserved.

**Is the traffic pattern applied to clients?**
No, it is a server-side setting; links do not include it.

**How do I reset statistics?**
Stop mita and remove `/var/lib/mita/metrics.pb` (this resets mita counters), or clear the `traffic`
table in the panel database.

## Related

- [Installation](installation.md)
- [Configuration](configuration.md)
- [Clients](clients.md)
