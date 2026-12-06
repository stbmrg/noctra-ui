# Clients and links

[Русский](../ru/clients.md) · **English**

Every user page contains QR codes, a Hiddify link, a subscription URL and alternative formats.
Use the format that matches your client.

## Formats

| Format | Where | Use with |
|---|---|---|
| Hiddify link | user page / `/sub/<token>/links` | Hiddify “add from clipboard” |
| `mierus://` simple | user page → details | official mieru client, manual import |
| `mieru://` standard | user page → details | official mieru client (`base64` protobuf) |
| `client.json` | `/sub/<token>/json` | official mieru client config |
| sing-box JSON | `/sub/<token>/hiddify` | **Hiddify** subscription |
| mihomo YAML | `/sub/<token>/clash` | Karing, ClashMi, Clash Verge Rev, Shadowrocket, ClashMetaForAndroid, husi |
| Subscription URL | `/sub/<token>` | browsers; Hiddify/Clash user agents redirect to `/hiddify` or `/clash` |

The Hiddify link follows the format produced by Hiddify Manager:

```
mieru://USER:PASSWORD@HOST/?handshake-mode=HANDSHAKE_NO_WAIT&mtu=1400&multiplexing=MULTIPLEXING_HIGH&port=42242&protocol=TCP&port=20200-20210&protocol=UDP#NAME
```

For Hiddify ≤ 5.5.5 set an **IP** in **Settings → Public host**: those versions cannot resolve a
domain inside a mieru profile.

## Hiddify

1. Add the subscription URL from the user page (`/sub/<token>/hiddify`), or copy the Hiddify link
   and use **Profiles → Add profile → From clipboard**.
2. Update the profile; two mieru outbounds appear — `<user> · mieru TCP` and `<user> · mieru UDP`.
3. Connect and check the latency/health indicator.

If the panel uses HTTPS with a self-signed certificate (for example, the Let’s Encrypt IP certificate
was not issued), Hiddify 5.9+ may reject the subscription URL with `ERROR TLS_CERT`. In that case use
the **Hiddify link** (import from clipboard), reinstall the panel with `--ip-cert`, or configure a
trusted certificate for a domain. See
[troubleshooting](troubleshooting.md#hiddify-error-tls_cert--the-server-certificate-is-not-trusted).

Hiddify receives a sing-box JSON with:

```json
{
  "type": "mieru",
  "tag": "user · mieru",
  "server": "203.0.113.10",
  "server_port": 0,
  "username": "user",
  "password": "secret",
  "multiplexing": "MULTIPLEXING_HIGH",
  "handshake_mode": "HANDSHAKE_NO_WAIT",
  "portBindings": [
    {"protocol": "TCP", "port": 42242, "portRange": ""},
    {"protocol": "UDP", "port": 0, "portRange": "20200-20210"}
  ]
}
```

## Clash-family clients

Use `/sub/<token>/clash` as a subscription (Karing, ClashMi, Clash Verge Rev, ClashMetaForAndroid,
Shadowrocket, husi) or import the YAML manually. The panel creates one proxy per port binding:

```yaml
proxies:
  - name: "phone · mieru · TCP 42242"
    type: mieru
    server: "203.0.113.10"
    port: 42242
    transport: TCP
    udp: true
    username: "user"
    password: "secret"
    multiplexing: MULTIPLEXING_HIGH
    handshake-mode: HANDSHAKE_NO_WAIT
```

A port range uses `port-range: "20200-20210"` and `transport: UDP`. A single proxy entry cannot contain
both `port` and `port-range`, hence one entry per binding.

## Official mieru client

- Standard link: `mieru import config "mieru://..."` (base64 protobuf).
- Simple link: `mieru import config "mierus://..."`; it lacks `socks5Port`, so a brand-new device may
  need ports configured manually.
- `client.json`: download and apply with `mieru apply config client.json`, then `mieru start`.

Verify a link without importing:

```bash
mieru explain config "mieru://..."
```

## QR code

The user page has two QR codes:

- **QR — Hiddify subscription** encodes the `/sub/<token>/hiddify` URL;
- **QR — direct link** encodes a `mieru://...` link for the official mieru client.

Scan the appropriate code or copy the subscription URL for desktop clients. QR codes are generated
locally by the panel; no external service is involved.

## Choosing a transport

- **TCP + UDP enabled** is the recommended default: TCP is faster, UDP survives TCP freezing in some
  networks.
- Several ports per transport improve resilience — the client picks one at random.
- If you disable a transport, its ports disappear from client configurations after the subscription is
  refreshed.
- MTU, multiplexing and handshake are client-side defaults from **Settings**; they must be compatible
  with the server (MTU 1280–1400).

## Verify the connection

- Hiddify/Karing: latency test and “connected” state.
- Official mieru: `mieru test`, `mieru get metrics` (`CurrEstablished > 0`,
  `FailedDirectDecrypt = 0`).
- Server: **Sessions**, `mita get connections`, **Diagnostics → metrics**, or
  **Diagnostics → Checks** (server-side ping/TCP/traceroute).

If the client connects but pages do not load, check DNS/MTU and the rules on the **Connections** page.

## Common import problems

| Symptom | Fix |
|---|---|
| Hiddify says unsupported profile | update Hiddify; mieru support depends on the app version |
| Hiddify cannot connect by domain | set an IP in **Settings → Public host** (≤ 5.5.5) |
| Clash client shows no proxies | use `/clash`, not `/hiddify` |
| Subscription 403 | user disabled or expired; check the user page |
| Subscription 404 | token rotated; copy the new URL |
| QR does not scan | enlarge the page or copy the link manually |

More: [Troubleshooting](troubleshooting.md).
