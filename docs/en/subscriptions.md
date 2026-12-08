# Subscriptions

[Русский](../ru/subscriptions.md) · **English**

Each user has a secret subscription token. The panel exposes the same configuration through several
formats so that Hiddify, Clash-family clients and the official mieru client can use one URL.

## Endpoints

| URL | Content type | Purpose |
|---|---|---|
| `/sub/<token>` | HTML | subscription landing page with two QR codes; redirects known clients to `/hiddify` or `/clash` |
| `/sub/<token>/hiddify` | `application/json` | sing-box JSON with a mieru outbound (Hiddify) |
| `/sub/<token>/clash` | `text/yaml` | mihomo / Clash Meta YAML (`type: mieru`) |
| `/sub/<token>/json` | `application/json` | official mieru `client.json` |
| `/sub/<token>/links` | `text/plain` | one Hiddify link and one `mierus://` link, newline separated |

The base URL comes from **Settings → Panel base URL** (or `--panel-url` during installation). If it is
empty, the panel uses the current request host.

## Subscriptions path

The default is `/sub/<token>`. Under **Settings → Access and client routing** you can use
another prefix, for example `/s7K2mQ/<token>`. Legacy `/sub/<token>` URLs keep working, so
previously issued links do not break.

Clash/mihomo routing is configured in the same place: **All through proxy** (the old behaviour)
or **Russia direct**. Russia direct emits rule providers and a DNS policy; MIT-compatible
sources are mirrored at `/{sub}/rules/...`. If the mirror is not ready, upstream URLs are used.
The Hiddify subscription is unchanged.

## Multiple servers

For servers managed by the panel use **Nodes**: the `noctra-node` agent synchronises selected users,
ports, MTU and traffic pattern, and each node gets a separate password. Nodes without a recent
successful check are automatically excluded from new subscriptions. See [Managed nodes](nodes.md).

The section below covers **static additional servers** under **Connections → Additional servers**:
they are not managed by the panel and use the current user password. Each entry has a name, an IP
address or domain, and ports in the form `42242/tcp, 20200-20210/udp`. A server can be temporarily
disabled; it is then omitted from new subscription responses.

How the formats change:

| Format | Behaviour with additional servers |
|---|---|
| `/clash` | all servers in `proxies`; with two or more servers an `AUTO` `fallback` group with a health check is added and selected in `PROXY` by default |
| `/hiddify` | multiple mieru outbounds; with two or more servers an `AUTO` `urltest` group is added. Group support depends on the client |
| `/json` | static servers with identical passwords share one `client.json` profile; managed nodes with different passwords produce separate profiles |
| `/links` | Hiddify link and `mierus://` for the current server; with identical passwords the third line is a standard `mieru://` link containing all servers |

With one server the subscription output stays exactly as before, without an `AUTO` group. The standard
`mieru://` link (base64 configuration) contains every server and imports into the official client as
one multi-server profile; the short Hiddify link and `mierus://` describe the current server only.

**Important:** this is not remote node management. The panel only publishes addresses and ports:
- every additional server must have a user with the same username and password as the panel;
- mieru settings must be compatible: traffic pattern, MTU and multiplexing;
- the ports must be open in the firewall;
- the panel does not check server health or switch traffic; the client does that;
- for **static** endpoints, quotas, traffic, expiry and user disabling apply only to the current
  server: when you change a password, disable or delete a user, repeat it on every server;
- for **managed nodes** the panel syncs selected users, quotas, expiry and disabling, but does not
  aggregate traffic from every node;
- the additional server list is shared by every user of the panel;
- servers from the same provider or network may fail together.

Use Clash/mihomo or a Hiddify build with group support for automatic failover. If the client does not
support groups, it will show several independent servers and you will have to switch manually.

## Transport selection (UDP/TCP)

Any subscription URL accepts a `transport` parameter:

- `?transport=udp` — only UDP mieru ports are emitted;
- `?transport=tcp` — only TCP ports;
- without it — all ports (the default).

Example: `https://panel.example.com/sub/TOKEN/clash?transport=udp`. This is useful for testing
the ~16 KB TCP cutoff workaround and for routers that need one transport. If the requested
transport is not configured on the server, the subscription returns HTTP 400. The parameter is
preserved across the User-Agent redirect.

## Headers

Every subscription response includes:

```
Subscription-Userinfo: upload=0; download=123456789; total=10737418240; expire=1798761600
Profile-Title: alice · mieru
Profile-Update-Interval: 6
```

- `download` — traffic for the last 30 days (mita counter);
- `total` — quota limit in bytes, `0` if unlimited;
- `expire` — Unix timestamp of the end of the validity date, `0` if no expiry;
- `Profile-Update-Interval` — suggested refresh interval in hours.

Clients display remaining traffic and days based on these headers.

## Status codes

| Code | Meaning |
|---|---|
| `200` | subscription returned |
| `403` | user is disabled or expired (text explains which) |
| `404` | token does not exist or was rotated |

## Rotating the token

Open the user page → **Subscription token → Rotate**. The old URL stops working immediately; update
the client with the new URL. Rotate after sharing a link by mistake.

## Examples

```bash
# Hiddify / sing-box
curl -fsS https://panel.example.com/sub/TOKEN/hiddify | jq '.outbounds[] | select(.type=="mieru")'

# Clash / mihomo
curl -fsS https://panel.example.com/sub/TOKEN/clash

# Official mieru client config
curl -fsS https://panel.example.com/sub/TOKEN/json -o client.json
```

## How clients pick the format

- Hiddify should be given `/hiddify` (or the Hiddify link / QR).
- Karing, ClashMi, Clash Verge Rev, Shadowrocket, ClashMetaForAndroid, husi — `/clash`.
- Official mieru — `mieru://`, `mierus://` or `/json`.

Some clients auto-detect the format from the URL; if yours does not, use the explicit endpoint.
`/sub/<token>` is a human-facing HTML page. If the User-Agent looks like Hiddify/sing-box or a
Clash-family client, the panel redirects to `/hiddify` or `/clash`. Prefer explicit endpoints,
because User-Agent detection is best-effort.

## Security

The token is a bearer secret: anyone who knows the URL can download the user's configuration.
- Do not publish subscription URLs.
- Use HTTPS for the panel (`--panel-url https://...`).
- Rotate tokens when devices are lost.
- Disabling or expiring the user makes the subscription return `403`, but does not erase the token.

## Related

- [Clients and links](clients.md)
- [Server and users](configuration.md)
- [Troubleshooting](troubleshooting.md)
