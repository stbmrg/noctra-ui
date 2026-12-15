# Installation

[Русский](../ru/installation.md) · **English**

Noctra UI is installed by a single shell script. It supports Ubuntu 24.04+, Debian 12+ and
RHEL-compatible 9+ on amd64/arm64, installs a static binary, creates a systemd unit and keeps all
data in `/etc/noctra-ui`.

## Requirements

- root access (the installer writes to `/usr/local/bin`, `/etc` and systemd);
- a public IPv4/IPv6 address and the ability to open ports;
- `curl` and `tar` (present on supported distributions);
- 512 MB RAM for the panel; 1 GB+ recommended if mita runs on the same host.

## One-command installation

Recommended, works from any user with sudo:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh | sudo bash
```

Non-interactive with options:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh \
  | sudo bash -s -- --port 2096
```

Already root:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh)
```

The script is also published as a file, so you can inspect it first:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh -o /tmp/noctra-install.sh
less /tmp/noctra-install.sh
sudo bash /tmp/noctra-install.sh
```

## Options

| Option | Default | Description |
|---|---|---|
| `--port N` | `2096` (interactive) | panel HTTPS/HTTP port; asked during a normal install |
| `--tcp-port N` | random free port (interactive) | mieru TCP port; asked on first install |
| `--udp-range A-B` | random free range (interactive) | mieru UDP range; `none` disables UDP |
| `--listen ADDR` | `0.0.0.0` | listen address; use `127.0.0.1` behind a reverse proxy |
| `--domain DOMAIN` | — | domain for the certificate / Let’s Encrypt |
| `--email EMAIL` | — | Let’s Encrypt account email (optional) |
| `--ip-cert` | asked | trusted short-lived Let’s Encrypt certificate for the public IP |
| `--self-signed` | asked | generate a self-signed certificate without prompting |
| `--letsencrypt` | asked | obtain a Let’s Encrypt certificate for `--domain` |
| `--lang ru\|en` | asked | installer language |
| `--no-tls` | off | serve over HTTP only |
| `--tls-cert PATH` / `--tls-key PATH` | — | serve the panel over HTTPS directly |
| `--panel-url URL` | — | public base URL used in subscription links (e.g. `https://panel.example.com`) |
| `--version V` | `1.2.0` | panel version to download |
| `--ref REF` | `refs/heads/main` | git ref (branch, tag, commit) for downloads |
| `--repo OWNER/REPO` | `stbmrg/noctra-ui` | download source repository (forks) |
| `--binary PATH` | — | install a local binary, skip download |
| `--dry-run` | off | download and verify the archive, then exit without installing |
| `--no-mita` | off | skip the automatic `mita` install (advanced) |
| `--mita-version V` | latest | mita/mieru version to install |
| `--yes` | off | non-interactive defaults (IP certificate when possible, otherwise self-signed) |
| `--no-start` | off | install without starting the service |
| `--force` | off | bypass the OS version check |

## What the installer does

1. Checks root, OS, architecture and required tools.
2. Downloads the release archive from GitHub **Release Assets** and verifies its SHA256.
3. Installs `/usr/local/bin/noctra-ui` (0755).
4. Creates `/etc/noctra-ui` (0700) for the database, AES key and initial credentials.
5. Installs the official `mita`/mieru package automatically (unless `--no-mita`) and enables its service.
6. Obtains a trusted short-lived Let’s Encrypt IP certificate via `acme.sh` (HTTP-01, falling back to TLS-ALPN-01 on 443; auto-renewed), a domain certificate, or a self-signed certificate, then writes `/etc/systemd/system/noctra-ui.service`.
7. Starts the panel over HTTPS and waits for `/healthz` (the first login URL uses `https://`).
8. Prints the URL and the generated administrator credentials.

Before the questions, the installer asks you to choose Russian or English. An IP certificate needs
an externally reachable port 80; `acme.sh` installs a cron job and renews the certificate automatically.

The panel generates a random administrator password on the first start and stores it in
`/etc/noctra-ui/initial_admin.txt` (0600). The file is not recreated on later starts.

## Build from source

To avoid running the prebuilt binary, build the panel yourself:

```bash
git clone https://github.com/stbmrg/noctra-ui.git
cd noctra-ui
go test ./...
go build -trimpath -ldflags "-s -w -X github.com/stbmrg/noctra-ui/internal/config.Version=dev" \
  -o build/noctra-ui ./cmd/noctra-ui
```

You can pass the result to the installer with `--binary build/noctra-ui`. Release archives are built
by GitHub Actions and attached to Release Assets; they are not committed under `dist/`.

## “Not secure” in the browser and PWA does not install

This means the panel uses a self-signed certificate; it is not a panel bug. Check it:

```bash
echo | openssl s_client -connect YOUR_IP:PORT -servername YOUR_IP 2>/dev/null \
  | openssl x509 -noout -issuer -subject
```

If `issuer` and `subject` are equal, the certificate is self-signed: browsers show “Not secure”
and the service worker (and PWA) is blocked. Issue a trusted certificate by reinstalling the panel
(panel data is preserved):

```bash
# short-lived Let’s Encrypt certificate for the IP; TCP port 80 must be free and reachable
sudo bash install.sh --ip-cert --port 2541
# or for a domain
sudo bash install.sh --domain panel.example.com --letsencrypt
```

If a Let’s Encrypt certificate for the domain already exists (for example, it is used by nginx),
the installer reuses it without occupying ports 80/443:

```bash
sudo bash install.sh --domain panel.example.com --letsencrypt --port 2541
```

Open the panel at `https://panel.example.com:2541`; the certificate name matches, the browser
shows a secure connection and PWA installation is available. If the certificate is not under `/etc/letsencrypt/live/<domain>`, find the nginx paths and pass
them explicitly:

```bash
sudo nginx -T | grep -E 'ssl_certificate(_key)? '
sudo bash install.sh --domain panel.example.com --port 2541 \
  --tls-cert /path/fullchain.pem --tls-key /path/privkey.pem \
  --panel-url https://panel.example.com:2541
```

Certificate paths can also be changed after installation under **Settings → TLS certificate**.

If there is no ready certificate and port 80 is busy or blocked, the installer automatically tries
TLS-ALPN-01 on port 443. Free and open 80 or 443 (for an IP certificate), or use a domain with DNS
validation. Check ports with `ss -lntp 'sport = :80'` and `ss -lntp 'sport = :443'`.

## First login

1. Open the HTTPS URL printed by the installer. With a self-signed certificate the browser shows “Not secure”; this is expected.
2. Log in with the credentials from the installer output or `initial_admin.txt`.
3. Change the password — the panel requires it before any other page.
4. Language (RU/EN) and theme are switched in the top bar and in **Settings**.
5. PWA installation requires HTTPS with a trusted certificate (Let’s Encrypt for the IP or a domain). A self-signed certificate blocks the service worker, so the install button will not appear.

## Management

On the server, run:

```bash
sudo noctra-ui
```

The menu provides:

1. service status;
2. stop;
3. restart;
4. start;
5. access details — URL, port, version, data path and the **current** administrator
   login/password;
6. full uninstall with confirmation;
7. reset the administrator password to a new random value;
8. backups — create, list paths, restore, delete, schedule and the pre-update copy;
9. reinstall panel — creates a pre-update backup and reinstalls the binary, then restarts the
   service. If the panel already has a backup password, it is used; otherwise the CLI asks for one;
10. update — submenu for the Noctra UI panel, mieru-proxy, or both. The panel channel (Stable/Beta)
    is selected separately; mieru is always updated from Stable. A pre-update backup is created first
    and its server path is printed after the update.

In every submenu the last numbered item is **Back** (return one level up) and **0) Exit** quits the
CLI. The main menu has no Back item.

Full uninstall removes the service, binary and `/etc/noctra-ui`; the `mita` package and its
configuration are left untouched.

## HTTPS certificate

During an interactive install the script asks for the language, panel port and certificate mode:

1. **Let’s Encrypt for IP** — a trusted short-lived certificate for the public IP; requires an
   externally reachable port 80. `acme.sh` renews it automatically via cron and restarts the panel.
   This is the recommended mode without a domain; Hiddify accepts this certificate.
2. **Let’s Encrypt for a domain** — needs a domain pointing to the server and a free port 80.
3. **Self-signed** — the browser shows a warning; mobile clients may refuse to download subscriptions.
4. **HTTP** — not recommended.

Existing certificates can be supplied with `--tls-cert` and `--tls-key`. The generated certificate
lives in `/etc/noctra-ui/tls/`; for an IP certificate `acme.sh` keeps the renewal configuration and
cron job. IP certificates use an **RSA 2048** key and the shorter
`YR1 → Root YR → ISRG Root X1` chain, which is more compatible with older browsers. If a browser
already showed a warning, fully restart it after the certificate is replaced.

A self-signed certificate is fine for signing in to the panel in a browser (after accepting the
warning), but mobile clients such as Hiddify 5.9+ do not trust it and may refuse to download the
subscription URL. For subscriptions, use a trusted Let’s Encrypt IP certificate, a domain with a
trusted certificate, or the direct Hiddify link from the user page.

## mieru (mita)

The installer installs the official package automatically and enables `mita`. The proxy starts after
the first user is created. Open the **Updates** section for later changes: the mieru card shows the
installed version, status and **Check for updates**. The check dialog lets you choose the latest or an
older stable version (for rollback) and install it. The panel checks for mieru updates automatically
when signing in. **Start / Stop / Restart / Reload** remain available in Diagnostics.

## Ports and firewall

| Port | Purpose |
|---|---|
| `2096/tcp` | panel (restrict by IP/VPN or put behind HTTPS) |
| mieru TCP port | picked by the installer from free ports at random (for example `42242/tcp`); set it with `--tcp-port` |
| mieru UDP range | picked at random (for example `20200-20210/udp`); `--udp-range none` disables UDP |

Random ports are the default on purpose: fixed `42242/tcp` and `20200-20210/udp` are a well-known mieru fingerprint. The installer prints the exact ports at the end.

UFW (use the ports printed by the installer; the example below uses `42242/tcp` and `20200-20210/udp`):

```bash
ufw allow 2096/tcp
ufw allow 42242/tcp
ufw allow 20200:20210/udp
ufw reload
```

In cloud providers also open the same ports in the security group. The panel never changes the
firewall automatically.

Verify listeners (for the example above):

```bash
ss -tlnp | grep -E '2096|42242'
ss -ulpn | grep 20200
```

## HTTPS

Direct TLS:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh \
  | sudo bash -s -- --tls-cert /etc/ssl/panel.crt --tls-key /etc/ssl/panel.key \
      --panel-url https://panel.example.com
```

Reverse proxy (recommended): listen on loopback and terminate TLS in Caddy/nginx.

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh \
  | sudo bash -s -- --listen 127.0.0.1 --panel-url https://panel.example.com
```

Caddy example:

```caddyfile
panel.example.com {
    reverse_proxy 127.0.0.1:2096
}
```

Caddy/nginx must send `X-Forwarded-Proto: https`; the panel uses it for secure cookies.
Subscription links use `--panel-url`, so set it to the public HTTPS URL.

For local monitoring you can add a loopback listener:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh \
  | sudo bash -s -- --listen 127.0.0.1 --local-addr 127.0.0.1:2088
```

`/healthz` and `/metrics` on this address do not require a token, so it must bind to localhost
only. The public `/healthz` and `/metrics` endpoints remain for compatibility. The trusted
proxy list for `X-Forwarded-For`/`X-Forwarded-Proto` is under **Settings → Access and client
routing** (loopback by default).

## Coexistence with Hiddify Manager

If Hiddify Manager already runs mieru on `42242/tcp`, disable mieru in Hiddify or choose other ports
in Noctra UI. Two independent `mita` instances cannot listen on the same port.

## Update

The **Updates** section is available from the dashboard version card and the sidebar. When signing in,
the panel checks for panel and mieru updates automatically (at most once every 15 minutes). In the
panel card click **Check for updates**; when a version is available, click **Update**. The panel
downloads the Release Asset, verifies SHA256, replaces the binary and restarts the service;
`/etc/noctra-ui` is preserved. **What's new** opens the release notes.

Fallback: re-run the installer:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh | sudo bash
```

Update mieru from the **Updates** section. Choose the version in the check dialog; the install button
is enabled only when it differs from the installed version. mieru upgrades are stable-only; an older
version can be selected for rollback.

## Uninstall

One command — removes the service and binary, keeps data and mita:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/uninstall.sh | sudo bash
```

Full cleanup — panel data and mita as well:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/uninstall.sh | sudo bash -s -- --all
```

| Option | Effect |
|---|---|
| `--purge` | delete `/etc/noctra-ui` (database, secret key, credentials) |
| `--remove-mita` | remove mita, `/etc/mita`, `/var/lib/mita` |
| `--all` | same as `--purge --remove-mita` |
| `--keep-data` | keep `/etc/noctra-ui` (default) |

`--yes` is accepted for automation; the script never prompts.

Full guide: [Uninstall](uninstall.md).

## Verify the installation

```bash
systemctl status noctra-ui
journalctl -u noctra-ui -n 50 --no-pager
curl -fsS https://127.0.0.1:2096/healthz   # should print: ok
# self-signed: curl -kfsS https://127.0.0.1:2096/healthz
mita version
```

If the panel does not start, see [Troubleshooting](troubleshooting.md#panel-does-not-start).

## Next steps

- [Configure transports, ports and users](configuration.md)
- [Connect clients](clients.md)
- [Subscriptions](subscriptions.md)

