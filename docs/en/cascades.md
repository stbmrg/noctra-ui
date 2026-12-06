# Server cascade

A cascade is a chain **entry A → exit B → internet**. Clients connect to server A
as usual, but A sends outbound traffic to server B through a separate encrypted
mieru tunnel. No public SOCKS5 is exposed between A and B.

```
client → mita A (TCP/UDP) → mieru client on A (127.0.0.1)
       → mieru tunnel → mita B → internet
```

## Requirements

- Noctra UI 0.7.1 or newer on entry server A.
- Server B with mita and a dedicated user, for example `cascade-a`.
- The `mieru` client on A. The Noctra UI installer installs it with mita; check:

  ```bash
  /usr/local/bin/mieru version
  ```

- Free local ports on A. Defaults are `1181` (SOCKS5) and `8964` (RPC); both bind
  to `127.0.0.1` only.

## Setup

1. On server **B**, open its panel, create a dedicated user `cascade-a`, and copy
   its `mierus://...` link. Do not reuse a regular client's link.
2. On server **A**, open **Connections**.
3. In the **Server cascade** card fill in:
   - a name (for example `exit-b`);
   - the B `mierus://` link;
   - local SOCKS5/RPC ports if the defaults are taken;
   - the route: **all traffic** or only the listed domains/IPs;
   - optionally clear **Enable** to save the cascade disabled.
4. Click **Save**. The panel writes a local client config, creates the
   `noctra-cascade@<id>.service` systemd unit and applies the managed egress to
   mita on A.
5. Click **Check** to verify that the local SOCKS5 port is listening. Verify the
   actual exit from a client:

   ```bash
   curl --proxy socks5h://127.0.0.1:1181 https://ifconfig.me
   ```

   Run this **on A**; it should return server B's public IP.

## Routing

- **All traffic through the cascade** appends a `* → PROXY cascade-<id>` rule to
  the end of the egress list. Every user of A exits through B.
- **Only the listed domains and IPs** creates a rule for those values only. Other
  traffic follows your normal rules or goes direct.

User rules in the **Rules** block are evaluated before the managed cascade rule.
An explicit Direct or Block rule can therefore override the cascade. The managed
`cascade-<id>` proxy and rule are not editable in the SOCKS5 list; the cascade
card owns them.

Only one cascade is active at a time. Other entries may be stored disabled; the
list scrolls when there are more than five cascades.

## Failover and limitations

- If the connector on A dies, mita does not silently go direct: the cascade rule
  points at an unavailable local SOCKS5 and connections fail. This is fail-closed
  behaviour.
- The panel does not create the user on B automatically: B is a separate server
  with its own panel and access policy.
- The cascade affects the **whole server A**, not an individual user. This is a
  limitation of the current version.
- The B link is stored encrypted in SQLite (AES-256-GCM with the panel key). Do
  not paste it into tickets or public chats.
- After an A reboot, `mita` and `noctra-cascade@<id>` start automatically.

## Troubleshooting

```bash
systemctl status 'noctra-cascade@*'
journalctl -u 'noctra-cascade@*' -n 50 --no-pager
ss -lntp | grep 1181
sudo env MIERU_CONFIG_JSON_FILE=/etc/noctra-ui/cascade/1/client.json \
  /usr/local/bin/mieru describe config
```

If the card reports `mieru client binary ... not found`, install the client from
the official mieru release archive (`mieru_<version>_linux_<arch>.tar.gz`) into
`/usr/local/bin/mieru`, or re-run the installer with mita enabled.
