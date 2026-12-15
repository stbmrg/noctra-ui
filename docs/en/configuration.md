# Server and users

[Русский](../ru/configuration.md) · **English**

This page explains every setting of the **Server** page and how user accounts map to mita.

## Settings tabs

The **Settings** page is split into **General**, **Network**, **TLS and security**,
**Notifications**, **Protection** and **Audit** tabs. If the tabs do not fit, they never wrap to a
second row: the strip scrolls horizontally and the active tab is brought into view. The tab strip
is sticky below the top bar.

The active tab is kept in the URL (`?tab=...`), so `/settings?tab=security` can be bookmarked. In a
browser tab the last active tab is remembered even after a form save or validation error. A dot on
a tab means unsaved changes, the TLS badge warns about the certificate, and a green dot means
notifications or protection are enabled. Forms on different tabs save independently.

## Transports and ports

mieru can listen on TCP and UDP at the same time. Noctra UI exposes them as two independent
transport cards:

| Element | Meaning |
|---|---|
| TCP / UDP switch | whether this transport is included in the mita configuration |
| Port list | one or more ports or ranges for this transport |
| **Add port** | appends another port/range row |
| note | “At least one transport must stay enabled” |

Safety rules (enforced in the UI **and** on the server):

- at least one transport must remain enabled;
- an enabled transport must have at least one non-empty port;
- the last port of an enabled transport cannot be removed — disable the transport instead;
- ports of a disabled transport are not written to mita at all.

Port rules: `1025–65535`, a range like `20200-20210` must have the lower bound below the upper bound,
duplicates are rejected by mita. Several ports increase resilience: the client randomly picks one.
Open every configured port in the firewall and in the cloud security group.

By default the installer picks a random free TCP port and UDP range (previously `42242/tcp` and `20200-20210/udp` — a well-known mieru fingerprint); any valid ports can be set manually.

## Listen address

`listenIPAddress` limits the interfaces mita binds to. Empty means all interfaces. Set an address only
when the server has several public IPs and mieru must use one of them. Changing it restarts mita.

## MTU

`1280–1400`, default `1400`. Affects **UDP only** and must match the client. Lower it to `1280` if
UDP traffic is fragmented (some mobile networks).

## DNS

| Setting | Meaning |
|---|---|
| Dual-stack policy | `USE_FIRST_IP`, `PREFER_IPv4`, `PREFER_IPv6`, `ONLY_IPv4`, `ONLY_IPv6` |
| Static hosts | domain → IP map, one `domain=1.2.3.4` per line |

`PREFER_IPv4` is recommended when the server has no working IPv6. Static hosts are an exact-match
replacement for `/etc/hosts` and do not support wildcards.

## Advanced settings

| Setting | Meaning |
|---|---|
| User hint (`userHintIsMandatory`) | mandatory since mieru 3.41.0; the toggle was removed from the UI. Clients mieru ≤ 3.30.1 and mihomo ≤ 1.19.23 will not connect |
| Metrics interval | how often mita writes metrics to the journal (e.g. `10m`) |
| TCP idle timeout | closes idle TCP underlays after the given time (e.g. `15m`); empty disables it |

## Default client parameters

**Settings → Default client parameters** controls values embedded into new links and configs:

| Parameter | Meaning | Impact |
|---|---|---|
| MTU | UDP packet size | 1400 is typical; 1280 if the network drops large packets; must match the server |
| Multiplexing | how many connections are packed into one stream | higher reduces overhead and improves masking, but may add latency on lossy links |
| Handshake | `STANDARD` or `NO_WAIT` | `NO_WAIT` passes some blocking faster; old clients may not support it |

Profiles already issued keep their old values — refresh the client profile after changing them.

## Traffic pattern

Traffic pattern shapes packet sizes, padding, nonces and TCP fragmentation. Presets:

| Preset | Fragment | Nonce | Padding (middle/end) | Low entropy |
|---|---|---|---|---|
| Off | — | random | default | off |
| Light | 10 ms | printable subset | default | off |
| Medium | 30 ms | printable | 32 / 64 | off |
| Strong | 60 ms | fixed hex | 64 / 128 | 40-bit |
| TSPU (16 KB) | first segment 8–16 B, 2 fragments, 20 ms | printable subset | no padding | 56-bit |

Trade-off: stronger patterns are harder to classify but reduce throughput. Start with **Light**;
switch to **Medium/Strong** only if the connection is throttled or actively filtered.

Fine-tuning fields:

- `seed` — stable implicit pattern generation;
- `tcpFragment.enable` / `maxSleepMs` (0–100);
- `tcpFragment.target` — `SESSION` (default) or `FIRST_WRITE` (first TCP segment of a connection only), `minLen`/`maxLen` (0–1024, `0` means automatic), `maxFragments` (`0` — up to 16, or 2–16). These fields require mieru **3.41.0+**; the panel does not send them to older mita;
- `nonce.type` — `RANDOM`, `PRINTABLE`, `PRINTABLE_SUBSET`, `FIXED` (+ custom hex strings, ≤ 12 bytes);
- `padding.maxMiddlePaddingLen`, `maxEndPaddingLen` (0–255);
- `lowEntropy.mode` — `OFF`, `32`, `40`, `48`, `56` bits per 64-bit chunk.

## Connections

The **Connections** page is a separate UI for SOCKS5 proxies and egress rules. Raw egress JSON on the
Server page is no longer used.

| Element | Meaning |
|---|---|
| SOCKS5 proxy | name, host, port, optional username/password |
| Rule | domains and/or IP/CIDR values plus an action |
| Action | **Direct**, **Via SOCKS5** or **Block** |
| Order | rules are checked top to bottom; the first match wins |
| Default | if nothing matches, traffic goes direct |

Examples:

- `ads.example.com`, `tracker.example.com` → **Block**;
- `youtube.com`, `youtu.be`, `googlevideo.com` → **Via SOCKS5**, proxy `germany`;
- `192.168.0.0/16` → **Direct**.

The proxy must be reachable from the panel server; do not point it at the server itself or you create
a loop. Rule names must match configured proxy names. Unknown names and `PROXY` rules without a proxy
are rejected before saving. Proxy and rule rows can be reordered with the arrow buttons; order is
preserved.

### Additional servers

The **Additional servers** card on the same page accepts up to 10 fallback endpoints for
subscriptions. Enter a name, IP/domain and ports such as `42242/tcp, 20200-20210/udp`. A server can
be disabled with a checkbox without deleting it.

These are **static** endpoints: the panel does not create users there or check availability. The
username and password must match the panel, and mieru settings (traffic pattern, MTU, multiplexing)
must be compatible. The client receives several servers in the subscription and switches through
`AUTO`/`fallback` (Clash/mihomo) or `urltest` (Hiddify). For managed nodes with user synchronisation
use [Managed nodes](nodes.md). See [Subscriptions](subscriptions.md#multiple-servers).

### Named rules

A rule can have a name such as `YouTube`. One rule may contain several domains and several IP/CIDR
entries; they share one action and one set of proxies:

```text
Name:     YouTube
Domains:  youtube.com, youtu.be, googlevideo.com
IP/CIDR:  142.250.0.0/15, 172.217.0.0/16
Action:   Via SOCKS5 → germany
```

When a cascade is enabled, the action can be **Via cascade** instead of SOCKS5. It
sends the rule through exit server B; no proxy name is needed. To keep the rest of
the traffic out of the cascade, select the **Only via rules** route in the cascade
card. The Via cascade action requires an enabled cascade; without one the
configuration cannot be applied.

This is similar to a Hydra Route Neo rule group: the name is for readability and ordering, not for
mita. The panel sends only domains, IP/CIDR, action and proxy names to mita; the name stays in the
panel and is stripped from the mita configuration. Rule names must be unique.

The **Enabled** checkbox keeps a rule in the panel without sending it to mita. The order of enabled
rules is preserved.

Rules are evaluated top to bottom. If `YouTube` is above a catch-all rule, its traffic goes through
the selected proxy; if it is below, the first match wins. The automatic cascade rule is appended after
all rules (in All traffic and Only the listed domains and IPs modes), so a `DIRECT`, `REJECT` or
`PROXY` rule can override it. In Only via rules mode there is no automatic rule: only rules with the
Via cascade action use B.

GeoIP/GeoSite tags and automatic category expansion are not supported yet; paste ready domain and
CIDR lists. Bulk list import can be added separately.

### Importing a list into a rule

Each rule row has an **Import** button. Choose a file or paste text. Supported formats:

- **Text / Comma** — domains, IPs or CIDR, one per line or comma-separated;
- **Keenetic Routes (.bat)** — IPv4/CIDR only;
- **Keenetic KVAS** — domains and IPv4/CIDR;
- **Keenetic DNS** — domains only, including wildcards;
- **Dnsmasq ipset / nfset** — domains from `ipset=` lines;
- **ClashX** — `DOMAIN-SUFFIX`, `DOMAIN`, `IP-CIDR`;
- **Sing-box rule-set JSON** — `domain`/`domain_suffix`/`ip_cidr`;
- **iplist JSON** — a domain → IP list object;
- **MikroTik Script** — `address-list add`;
- **Amnezia JSON** — `hostname`/`ip`.

For `.bat` the panel shows a warning that domains and IPv6 are not included. For a site such as
YouTube, prefer KVAS/Keenetic DNS or add domains with a second import. Continuing with `.bat`
requires an acknowledgement.

Large lists are split automatically into parts of **3,000 entries**, named sequentially:
`YouTube 1`, `YouTube 2`, …. A warning shows the number of parts. The server limit is **30,000
entries** and **5 MB per import**. Duplicates are removed; every part keeps the action, proxies and
enabled state of the source rule.

## Sign-in security

Enable TOTP under **Settings → Two-factor authentication**. After enabling, sign-in requires
the password and a six-digit code; ten recovery codes are shown once. Reusing a code is
rejected. 2FA can only be reset from the SSH menu:

```bash
sudo noctra-ui
# option 11 — Reset 2FA
```

**Settings → Access and client routing** contains `trusted_proxies`. `X-Forwarded-For` and
`X-Forwarded-Proto` are accepted only from those IPs/CIDRs. Behind Caddy/nginx keep loopback
(`127.0.0.1/32,::1/128`) and pass headers only from the proxy itself. This fixes the real
client IP for rate limiting and `Secure` cookies.

## Panel TLS certificate

Use **Settings → TLS certificate** to enter absolute paths to a certificate and private key on
the server. This is useful when TLS is already managed by another proxy (nginx, Caddy, 3x-ui) or
when the certificate was issued by certbot/acme.sh. The panel verifies that the files are readable,
form a pair and are not expired, saves the paths and restarts the service after 3 seconds.

Common locations:

- Let’s Encrypt / certbot — `/etc/letsencrypt/live/<domain>/fullchain.pem` and `privkey.pem`;
- Noctra installer — `/etc/noctra-ui/tls/panel.crt` and `panel.key`;
- nginx / 3x-ui — paths from `nginx -T | grep -E 'ssl_certificate(_key)? '`, often `/etc/nginx/ssl`, `/etc/ssl`, `/root/cert`;
- Caddy — the Caddyfile/`caddy list-certificates` path, usually under `/var/lib/caddy/.local/share/caddy/certificates`.

The certificate SAN must match the address used to open the panel: a domain certificate does not
remove the warning when opening the panel by IP. PWA requires a trusted certificate; a self-signed
certificate is shown as “Not secure”. When enabling HTTPS for the first time, open
`https://<address>:<port>` after the restart.

## Client routing

**Russia direct** affects the Clash/mihomo subscription:

- Russian domains and IPs go direct;
- everything else goes through `PROXY`;
- Russian rule-set DNS uses `77.88.8.8`, the rest uses DoH;
- custom **direct / proxy / block** lists are configured in settings.

Rules apply after the client refreshes its subscription. The Hiddify subscription (`/hiddify`)
is unchanged for now: Hiddify manages TUN, DNS and routing itself. Existing installations keep
the legacy all-through-proxy mode; new installations start with Russia direct and can switch
it in settings.



| Field | Meaning |
|---|---|
| Username | 1–32 chars, `A-Z a-z 0-9 _ . -`, unique |
| Password | generated or set manually (≥ 8 chars); can be revealed and rotated |
| Quota | rolling window: N days and a limit in GB; `0` means unlimited |
| Valid until | date after which the user is disabled automatically |
| Allow private networks | permits `10/8`, `172.16/12`, `192.168/16` as destinations |
| Allow server loopback | permits `127.0.0.1` on the server (enable only if needed) |
| Subscription token | secret used by `/sub/<token>` URLs; can be rotated |

mita stores only password hashes, so the panel keeps an encrypted copy of each client password
(AES-256-GCM). Without `/etc/noctra-ui/secret.key` those passwords cannot be recovered — links would
have to be regenerated.

Expired users are excluded from the mita configuration by a background task and on every apply.
Deleting a user removes them from the configuration; existing sessions may stay until they close.

## Applying changes

When you press **Save and apply**, the panel:

1. builds a complete mita `server.json` from the stored settings and active users;
2. runs `mita replace config` and validates the result;
3. runs `mita reload` if only users/logging changed, or `mita stop && mita start` when ports, MTU,
   DNS, advanced settings, traffic pattern or outbounds changed;
4. starts mita if it is not running.

If mita is not installed, the settings are still saved, but the panel reports that mita is missing.
The **Effective mita configuration** block at the bottom of the page shows what mita actually has.

## Traffic statistics

`mita get users` provides 1/7/30-day counters per user; the panel shows them in the user list and on
the user page. A background job stores a snapshot every 5 minutes and builds the 30-day trend chart on
the dashboard. Traffic is counted by mita and survives panel restarts; deleting the panel database does
not reset mita counters.

## Limits

- the panel manages a local mita instance and nodes through the `noctra-node` agent; static
  additional subscription servers are not managed; there is no full HA control plane;
- no billing, payments or Telegram bot;
- traffic pattern is a server-side setting and is not embedded into client links.

## Next

- [Clients and links](clients.md)
- [Subscriptions](subscriptions.md)
- [Operations and security](operations.md)


## Panel runtime flags

The `noctra-ui` binary accepts flags; defaults can be overridden with `NOCTRA_*` environment variables.

| Flag | Default | Purpose |
|---|---|---|
| `--addr` | `:2096` (`NOCTRA_ADDR`) | public panel address |
| `--local-addr` | — (`NOCTRA_LOCAL_ADDR`) | loopback listener for `/healthz` and `/metrics` without a token |
| `--data-dir` | `/etc/noctra-ui` as root (`NOCTRA_DATA_DIR`) | database, `secret.key`, certificates |
| `--tls-cert` / `--tls-key` | — (`NOCTRA_TLS_CERT` / `NOCTRA_TLS_KEY`) | HTTPS directly, without a reverse proxy |
| `--mita-bin` | `/usr/bin/mita` (`NOCTRA_MITA_BIN`) | mita binary path |
| `--mieru-bin` | `/usr/local/bin/mieru` (`NOCTRA_MIERU_BIN`) | mieru client used by cascades |
| `--panel-url` | — (`NOCTRA_PANEL_URL`) | public base URL for subscription links |
| `--demo` | off | mock mita backend for UI development |
| `--version` | — | print the version and exit |
