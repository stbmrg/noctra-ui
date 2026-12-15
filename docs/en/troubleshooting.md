# Troubleshooting and FAQ

[Русский](../ru/troubleshooting.md) · **English**

## Panel does not start

```bash
systemctl status noctra-ui
journalctl -u noctra-ui -n 100 --no-pager
```

| Cause | Fix |
|---|---|
| port is already in use | `ss -tlnp | grep 2096`; change `--port` and reinstall |
| data directory permissions | `chown root:root /etc/noctra-ui && chmod 700 /etc/noctra-ui` |
| TLS files missing/invalid | check `--tls-cert/--tls-key`, PEM format, readable by root |
| binary is not executable | `chmod +x /usr/local/bin/noctra-ui` |
| unit was not reloaded | `systemctl daemon-reload && systemctl restart noctra-ui` |

`/healthz` must return `ok`.

## Browser says “Not secure” on `https://IP:2096`

First confirm which certificate the panel is serving:

```bash
openssl s_client -connect 203.0.113.10:2096 -servername 203.0.113.10 </dev/null 2>/dev/null \
  | openssl x509 -noout -issuer -dates -text | grep -A2 'Subject Alternative Name'
```

If the output contains `Issuer: ... Let's Encrypt`, `IP Address:203.0.113.10`, and the validity
period has not expired, the server is configured correctly. Let’s Encrypt IP certificates use the
short-lived profile: they have **no CN**, and the identity lives in SAN. This is normal.

If the browser still says “Not secure”:

- **Brave and Chromium** sometimes cache the old state after a self-signed certificate is replaced by
  a trusted one. Fully quit the browser (not just the tab), reopen it, or test the address in a
  **private window**. In Brave, also check “Manage certificates” in security settings and remove an
  old exception for the IP.
- Make sure the client and server clocks agree; a skew of more than a few minutes invalidates a
  certificate.
- If the panel uses a **self-signed** certificate (issuer equals subject), reinstall it with
  `--ip-cert` for Let’s Encrypt or `--domain` for a domain.
- Older browsers and some mobile WebViews may not show IP certificates as secure. For a public
  panel, use a domain with a regular certificate.

Background on the browser cache: [Brave issue #51291](https://github.com/brave/brave-browser/issues/51291).

## Cannot sign in

- Credentials are printed by the installer and stored in `/etc/noctra-ui/initial_admin.txt`.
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

Re-run the panel installer: it installs mieru automatically. If the service is
inactive, check `journalctl -u mita -e` and the configuration errors reported by the panel. In
**Diagnostics**, click **Check service status** — the card shows the full `systemctl status mita`
instead of `n/a`.

## The mieru port is busy

Another mita/Hiddify instance already listens on the port (use the mieru TCP port from your settings; the example below uses 42242):

```bash
ss -tlnp | grep 42242
```

Stop the conflicting service or choose another port in **Server → Ports and transports**. The panel
writes a new configuration and restarts mita.

## Network checks

Use **Diagnostics → Checks** to narrow down connectivity problems:

| Check | When to use it | What it means |
|---|---|---|
| Ping | check whether a domain/IP replies | no reply is not always a failure; ICMP may be blocked |
| TCP port | check whether a port is open (443, 22, mieru port) | a successful connection means the port is reachable |
| Traceroute | find where connectivity is lost | shows the route; may take up to 25 seconds |

Checks run from the panel server, not from your device. If ping fails but a TCP port opens, ICMP is
simply blocked. If both ping and TCP fail, inspect the firewall and cloud security group.

## Client connects but nothing loads

| Check | Command / place |
|---|---|
| ports open externally | cloud security group + `ufw status` |
| client uses the same port/protocol | compare the user page with `mita describe config` |
| time skew ≤ 4 minutes | `timedatectl status` on both sides |
| wrong password | rotate the user password and re-import |
| MTU mismatch | set 1280 on client and server, test again |
| mita is running | **Diagnostics → status** |
| connection rules | an incorrect **Block** rule on the **Connections** page can block destinations |

## Slow connection

1. Enable BBR in **Settings → Network and acceleration** (when the kernel supports it).
2. Try MTU 1280 for UDP.
3. Lower multiplexing in **Settings → Default client parameters** if the server CPU is saturated.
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

### Hiddify: `ERROR TLS_CERT` / “The server certificate is not trusted”

This is not a mieru error. The panel was installed with a **self-signed HTTPS certificate** (for
example, `CN=203.0.113.10`, issuer the same). A browser can be told to accept it, but Hiddify 5.9+
validates the TLS chain and refuses to download `https://IP:2096/sub/...`. Earlier versions may have
worked if the panel used `--no-tls`, the link used `http://`, or the client did not validate the
certificate.

Options:

1. **Fastest** — do not use the subscription URL; copy the **Hiddify link** from the user page and
   choose **Profiles → Add profile → From clipboard** in Hiddify. It contains the full configuration
   and does not make an HTTPS request to the panel.
2. **Correct option for subscriptions** — install a trusted certificate:
   - if you do not have a domain, reinstall the panel with `--ip-cert`: Let’s Encrypt issues a
     short-lived certificate for the public IP (port 80 must be reachable for renewal), and
     Hiddify 5.9+ usually accepts it;
   - if Hiddify still rejects the IP certificate (an older version or no trust in the new Let’s
     Encrypt chain), point a domain such as `panel.example.com` to the server IP;
   - re-run the installer with `--domain panel.example.com --email you@example.com --letsencrypt`;
   - set **Settings → Server and subscriptions → Panel public URL** to
     `https://panel.example.com`;
   - copy the subscription URL again.
3. **IP only, trusted networks only** — reinstall with `--no-tls` and use `http://IP:2096`. This is not
   recommended on the public internet: subscription tokens and panel traffic are unencrypted.

Importing a self-signed CA into the phone trust store is possible, but it is less convenient for
Hiddify and is not recommended as the primary solution.

## Config apply fails

The panel shows validation errors above the form. Common causes:

- a transport enabled without ports, or both transports disabled;
- a port outside `1025–65535` or an invalid range;
- MTU outside `1280–1400`;
- duration not in the `30s`, `5m`, `1h30m` format;
- unknown proxy names or `PROXY` without `proxyNames`;
- a **Via SOCKS5** rule has no proxy name or references an unknown proxy;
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

## Backups

### A backup is not created

1. Open **Backups** and make sure the backup password is set.
2. Check that the service is running: `systemctl status noctra-ui`.
3. Check directory permissions and free space:
    ```bash
    ls -ld /var/backups/noctra-ui /etc/noctra-ui
    df -h /var/backups
    ```
4. For an automatic copy, check the schedule: it runs after **04:00 server time** and keeps the last
   3 copies in `/var/backups/noctra-ui/scheduled`.
5. The error is also shown in **Backups → Last run** and in the audit log.

### `.ncbak` does not restore

- Make sure the archive is complete and has the `.ncbak` extension.
- The archive password cannot be recovered; use the password that was used to create the copy.
- Restore replaces users and settings, signs out sessions and clears current traffic/audit data;
  TLS certificates are not changed.
- In the SSH menu `sudo noctra-ui → Backups → Restore from file`, enter the archive path, password
  and the new panel URL.

## Collect diagnostics

```bash
systemctl status noctra-ui mita
journalctl -u noctra-ui -n 200 --no-pager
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
Yes — use **Nodes** and the `noctra-node` agent: the panel syncs users and status over HTTPS with
separate tokens and per-node passwords. You can also add up to 10 static endpoints under
**Connections → Additional servers** without an agent; the panel does not manage them, and the client
switches through `AUTO`/`fallback`.

**Where are client passwords stored?**
Encrypted with AES-256-GCM in `panel.db`; mita itself stores only hashes.

**Can I use a domain instead of an IP?**
Yes, except for Hiddify ≤ 5.5.5, which needs an IP in mieru profiles.

**Does the panel change my firewall?**
No. Open ports manually.

**How do I update?**
Re-run `install.sh`; data in `/etc/noctra-ui` is preserved.

**Is the traffic pattern applied to clients?**
No, it is a server-side setting; links do not include it.

**Why does a Via cascade rule not apply?**
The Via cascade action requires an enabled cascade, and manual rules are evaluated before the automatic
cascade rule. A `YouTube` rule above it with Direct or Via SOCKS5 overrides the cascade. See
[Server cascade](cascades.md#routing-and-rule-priority) for details.

**How do I check ping, a port or a route?**
Open **Diagnostics → Checks** and choose Ping, TCP port or Traceroute. Checks run from the panel server.

**Does the terminal store SSH passwords on the server?**
No. Connections live in an encrypted browser vault; host keys use TOFU.

**Can I install the panel as an app?**
Yes, over HTTPS. Use the install button in the top bar or “Add to Home Screen” in Safari.

**The panel is installed, but mita does not start?**
If there are no active users, mita will not start by design. Create the first user — the dashboard
and Diagnostics show a matching banner.

**How do I reset statistics?**
Stop mita and remove `/var/lib/mita/metrics.pb` (this resets mita counters), or clear the `traffic`
table in the panel database.

## Related

- [Installation](installation.md)
- [Configuration](configuration.md)
- [Server cascade](cascades.md)
- [Clients](clients.md)
- [Backups](backups.md)
