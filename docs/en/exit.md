# Internet exit

[Русский](../ru/exit.md) · **English**

The **Exit** section selects which IP address websites see when user traffic goes through `mita`.

| Mode | Websites see | When to use |
|---|---|---|
| **Direct** | the server IP address | default |
| **Cloudflare WARP** | a Cloudflare WARP address | when the server address is blocked or should not be exposed |

## How WARP works

1. The panel registers a free WARP device through the Cloudflare API (the same way the 1.1.1.1 app does) and receives a WireGuard configuration.
2. It creates the `noctra-warp` interface via `systemd-networkd` — `/etc/systemd/network/90-noctra-warp.netdev` and `90-noctra-warp.network`.
3. A policy rule `uidrange 1001-1001 → table 51820` is added for the `mita` user; the server's main route is not changed.
4. The panel checks that `https://www.cloudflare.com/cdn-cgi/trace` as `mita` returns `warp=on` and only then enables the mode; otherwise the changes are rolled back.

The panel, SSH, updates and other services keep using the server IP directly.

## Requirements

- Linux with active `systemd-networkd` (Ubuntu 24.04+/Debian 12 by default; RHEL/Rocky only when networkd is used);
- the WireGuard kernel module (included in the standard Ubuntu/Debian kernel);
- the `setpriv` utility (util-linux package, usually installed);
- the `mita` user (created by the mieru package).

## Limitations

- WARP is free, its address is shared with other users and speed is usually lower; review Cloudflare's terms of use beforehand.
- DNS: if `/etc/resolv.conf` points to the systemd-resolved stub (`127.0.0.53`), mita's DNS queries go through the local resolver and do not enter WARP. The panel shows a warning; to route DNS through WARP too, point `/etc/resolv.conf` at a plain DNS server.
- Switching the mode does not drop existing mita connections — the new address applies to new connections.
- Disabling WARP removes the `90-noctra-warp.*` files, the rule and the table.

## Checks

The “Check now” button (or reloading the page) runs `curl` as the `mita` user against `cdn-cgi/trace` and shows:

- **IP seen by websites** — the actual mita exit address;
- **Direct server IP** — the address without WARP;
- **WARP** — `warp=on` or `warp=off`.

## Files

| Path | What it is |
|---|---|
| `/etc/systemd/network/90-noctra-warp.netdev` | WireGuard interface (`root:systemd-network 0640`) |
| `/etc/systemd/network/90-noctra-warp.network` | addresses and `[RoutingPolicyRule]` for the mita uid |
| `exit_mode`, `warp_profile` in `panel.db` | the mode and the encrypted WARP profile |
