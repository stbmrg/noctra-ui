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
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh | sudo bash
```

Non-interactive with options:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh \
  | sudo bash -s -- --port 2096 --with-mita
```

Already root:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh)
```

The script is also published as a file, so you can inspect it first:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh -o /tmp/noctra-install.sh
less /tmp/noctra-install.sh
sudo bash /tmp/noctra-install.sh --with-mita
```

## Options

| Option | Default | Description |
|---|---|---|
| `--port N` | `2096` | panel HTTP/HTTPS port |
| `--listen ADDR` | `0.0.0.0` | listen address; use `127.0.0.1` behind a reverse proxy |
| `--tls-cert PATH` / `--tls-key PATH` | — | serve the panel over HTTPS directly |
| `--panel-url URL` | — | public base URL used in subscription links (e.g. `https://panel.example.com`) |
| `--version V` | `0.1.1` | panel version to download |
| `--ref REF` | `refs/heads/main` | git ref (branch, tag, commit) for downloads |
| `--repo OWNER/REPO` | `stbmrg/noctra-ui` | download source repository (forks) |
| `--binary PATH` | — | install a local binary, skip download |
| `--dry-run` | off | download and verify the archive, then exit without installing |
| `--with-mita` | off | install the official `mita` package |
| `--mita-version V` | latest | mita version for `--with-mita` |
| `--no-start` | off | install without starting the service |
| `--force` | off | bypass the OS version check |

## What the installer does

1. Checks root, OS, architecture and required tools.
2. Downloads `dist/v<version>/noctra-ui-linux-<arch>.tar.gz` from GitHub and verifies its SHA256.
3. Installs `/usr/local/bin/noctra-ui` (0755).
4. Creates `/etc/noctra-ui` (0700) for the database, AES key and initial credentials.
5. With `--with-mita`: installs the official `.deb`/`.rpm` and enables `mita`.
6. Writes `/etc/systemd/system/noctra-ui.service`, enables and starts it.
7. Waits for `/healthz`, prints the URL and the generated administrator credentials.

The panel generates a random administrator password on the first start and stores it in
`/etc/noctra-ui/initial_admin.txt` (0600). The file is not recreated on later starts.

## First login

1. Open `http://SERVER_IP:2096` (or your HTTPS URL).
2. Log in with the credentials from the installer output or `initial_admin.txt`.
3. Change the password — the panel requires it before any other page.
4. Language (RU/EN) and theme are switched in the top bar and in **Settings**.

## Install mita

**Option A — during installation:** add `--with-mita`.

**Option B — from the panel:** **Diagnostics → Install mita**. The panel downloads the official
package, installs it, enables `systemctl` and shows the log. This is the recommended path for updates.

**Option C — manually:**

```bash
curl -fSsLO https://raw.githubusercontent.com/enfein/mieru/refs/heads/main/tools/setup.py
sudo python3 setup.py
```

After installing mita, open **Server** and press **Save and apply** to write the panel configuration
and start the proxy.

## Ports and firewall

| Port | Purpose |
|---|---|
| `2096/tcp` | panel (restrict by IP/VPN or put behind HTTPS) |
| `42242/tcp` | mieru TCP (default, editable) |
| `20200-20210/udp` | mieru UDP range (default, editable) |

UFW:

```bash
ufw allow 2096/tcp
ufw allow 42242/tcp
ufw allow 20200:20210/udp
ufw reload
```

In cloud providers also open the same ports in the security group. The panel never changes the
firewall automatically.

Verify listeners:

```bash
ss -tlnp | grep -E '2096|42242'
ss -ulpn | grep 20200
```

## HTTPS

Direct TLS:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh \
  | sudo bash -s -- --tls-cert /etc/ssl/panel.crt --tls-key /etc/ssl/panel.key \
      --panel-url https://panel.example.com
```

Reverse proxy (recommended): listen on loopback and terminate TLS in Caddy/nginx.

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh \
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

## Coexistence with Hiddify Manager

If Hiddify Manager already runs mieru on `42242/tcp`, disable mieru in Hiddify or choose other ports
in Noctra UI. Two independent `mita` instances cannot listen on the same port.

## Update

Re-run the installer — it replaces the binary and the systemd unit, keeps `/etc/noctra-ui` and
restarts the panel:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh | sudo bash
```

Update mita from **Diagnostics → Install mita** (latest version by default).

## Uninstall

One command — removes the service and binary, keeps data and mita:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash
```

Full cleanup — panel data and mita as well:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash -s -- --all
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
curl -fsS http://127.0.0.1:2096/healthz   # should print: ok
mita version
```

If the panel does not start, see [Troubleshooting](troubleshooting.md#panel-does-not-start).

## Next steps

- [Configure transports, ports and users](configuration.md)
- [Connect clients](clients.md)
- [Subscriptions](subscriptions.md)

