# Russia: blocking reality (December 2026)

[Русский](../ru/russia.md) · **English**

> Snapshot of open sources as of **2026-12-04**. The situation changes monthly — re-check before
> moving servers or changing protocols.

## Two independent mechanisms

### 1. TCP freezing by network (AS)

Since 2025 TSPU equipment can “freeze” TCP connections to some foreign hosting networks: the connection
opens, 8–25 packets pass, then nothing arrives and no RST is sent. UDP usually keeps working.

Measured problem networks (unofficial, changes): OVH, Hetzner (including US/SG), DigitalOcean, M247,
HostPapa, GTHost, Packetra, Vultr, Scaleway, BuyVM, Clouvider, Glesys, iomart, TransitX. Smaller hosts
inherit the network of the upstream provider — check the **AS number**, not the brand.

### 2. IP blocks caused by client apps

Russian applications detect VPNs and report the exit IP. Blocks are per IP (neighbours in the same /24
may stay reachable) and can happen within days. The practical rule: **traffic must not exit from the
same IP it enters**. Use a SOCKS5 proxy on a second server for outbound traffic.

## What this means for mieru

- mieru does not use TLS and is not fingerprinted like VLESS/Reality, but it still runs over TCP or UDP.
- TCP is faster; UDP survives TCP freezing. Keep **both** transports enabled.
- Several ports per transport improve resilience — the client chooses one at random.
- MTU 1400 (or 1280 on mobile), user hint (mandatory since mieru 3.41.0), NTP and BBR (enabled in Settings) are
  baseline requirements.
- Traffic pattern can help under active DPI; start with Light, escalate only if needed.

## The ~16 KB cutoff (TSPU, 2026)

Since November–December 2026 some TSPU deployments reset TCP connections after the first
~16 KB of data. The handshake succeeds, some data is delivered, then the stream stalls or a RST
arrives. Reports point to two mechanisms:

1. **Network-level:** TCP to specific foreign hosting ASNs (Hetzner, OVH, Vultr and others) is
   cut regardless of payload.
2. **Payload heuristic:** the device reads ~16 KB after the handshake and drops the session if
   the stream looks like random noise (unstructured ciphertext).

What to try, in order:

- **UDP.** Enable UDP next to TCP. If only TCP is cut, the mieru UDP transport may pass.
- **TSPU preset.** On the Server page choose the **TSPU (16 KB)** traffic pattern: low entropy
  56, first-segment fragmentation 8–16 bytes / 2 fragments (mieru 3.41.0+), 20 ms pause,
  printable nonce, no padding. If it is not enough, raise low entropy to 40 or 32
  (more traffic overhead, but removes more “noise”).
- **Multiplexing.** Set LOW or OFF: more separate TCP connections, each with its own 16 KB
  budget; a single large stream may still hit the limit.
- **Port range.** A wider range makes the client pick a new port and 5-tuple more often.
- **AS/hosting.** If the cut repeats towards one network, settings will not help: change the AS,
  add a fallback server or use an entry in another network (see freeze-check below).

What does not help against a hard byte limit: MTU, padding (it can even hurt by adding random
bytes), or changing the port inside one connection. TCP fragmentation helps packet-level analysis
but does not raise the byte budget.

Clients: Clash/mihomo and the official mieru client receive the traffic pattern from the
subscription. Hiddify/sing-box does not support traffic patterns, but the server-side pattern
still shapes the server → client (download) direction.

### Test matrix

| Test | Change | Expected |
|---|---|---|
| 1 | TSPU preset, TCP | If the download works, low entropy/fragmentation helped |
| 2 | `?transport=udp` | If it works, only TCP is cut |
| 3 | mux HIGH → LOW/OFF | Helps when one tunnel consumes the 16 KB budget |
| 4 | Another AS/server | Helps when the cut is tied to the hosting network |

Download a file larger than 1 MB and note where the stream stalls. If every new connection
stops at ~16 KB, it is a network-level limit; low entropy and fragmentation cannot bypass it.

## Recommended setup

| Risk | Measure |
|---|---|
| TCP freeze in the hosting AS | enable UDP; test from Russia before paying |
| IP blocked after a few days | separate entry and exit (SOCKS5 on a second server) |
| Protocol probing | mieru without TLS, random padding, no domain required |
| Port-based blocking | multiple ports/ranges, random selection |
| Slow throughput | BBR in Settings, MTU 1400, lower multiplexing if CPU-bound |
| Time drift | NTP on client and server (±4 min) |

## Test a server from Russia

Use [freeze-check](https://github.com/MarkSinD/freeze-check) — it downloads a 256 KB test file from many
hosting networks and shows which ones freeze on your ISP:

```bash
mkdir freeze-check && cd freeze-check
curl -fsSLO https://raw.githubusercontent.com/MarkSinD/freeze-check/main/freeze-check.sh
curl -fsSLO https://raw.githubusercontent.com/MarkSinD/freeze-check/main/targets.tsv
bash freeze-check.sh scan --quick --wait
```

Check the owner/AS of your server:

```bash
bash freeze-check.sh owner your.server.example
```

Test your own server: run `serve` on the server, then `url` from a Russian connection with VPN off.
A download that completes abroad and stalls in Russia means the network is frozen — move to another AS.

## Operational checklist

1. Choose a hosting AS that passes the freeze test from your region.
2. Install Noctra UI; enable TCP and UDP; open every port.
3. Set MTU 1400, enable NTP; user hint is mandatory since mieru 3.41.0 and always enabled; enable BBR in **Settings → Network and acceleration**.
4. Create users; import the Hiddify/Clash subscription.
5. Keep a spare server in a different AS; TTL 300–600 for fast DNS moves.
6. Separate entry and exit IPs (SOCKS5 on a second server, or a Russian VPS for local traffic).
7. Re-test every 1–2 weeks; keep the panel and mita updated.

## Sources

- “Методичка по построению VPN, осень 2026”, Habr, 2026-11-07 — <https://habr.com/ru/articles/1103460/>
- “Из России режут не сайты, а целые сети”, Habr, 2026-11-10 — <https://habr.com/ru/articles/1104904/>
- freeze-check measurements and methodology — <https://github.com/MarkSinD/freeze-check>

## Related

- [Server configuration](configuration.md)
- [Clients](clients.md)
- [Troubleshooting](troubleshooting.md)
