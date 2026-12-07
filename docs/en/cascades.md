# Server cascade

A cascade is a chain **entry A → exit B → internet**. Clients connect to server A
as usual, but A sends outbound traffic to server B through a separate encrypted
mieru tunnel. No public SOCKS5 is exposed between A and B.

```
client → mita A (TCP/UDP) → mieru client on A (127.0.0.1)
       → mieru tunnel → mita B → internet
```

## Requirements

- Noctra UI 0.7.1 or newer on entry server A. The Via cascade action and the
  Only via rules mode were added in 0.7.5.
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
   - the route: **all traffic**, only the listed domains/IPs, or **only via rules**;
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

## Routing and rule priority

A cascade can be used in three ways:

| Cascade card mode | What the panel adds | When to use it |
|---|---|---|
| **All traffic through the cascade** | A catch-all `* → PROXY cascade-<id>` rule after your rules | The whole server A must exit through B |
| **Only the listed domains and IPs** | A rule for the listed domains/IPs after your rules | A list of sites should use B, everything else stays as usual |
| **Only via rules** | Only the local SOCKS5 proxy, no automatic rule | Individual rules with the Via cascade action should use B |

Evaluation order:

```text
your rules (top to bottom)
  → automatic cascade rule
    → direct
```

1. Rules in the **Rules** block are evaluated first. The first match wins.
2. If no rule matches, the automatic cascade rule is used (in All traffic or
   Only the listed domains and IPs modes).
3. If there is no automatic rule or it does not match, mieru goes direct.

A **Direct**, **Via SOCKS5** or **Block** rule therefore overrides the cascade:
it is above the automatic rule. The same applies to the Only via rules mode.

### Route only YouTube through B

1. Enable the cascade and select the **Only via rules** route.
2. In the **Rules** block, create a `YouTube` rule:
   - domains `youtube.com`, `youtu.be`, `googlevideo.com`;
   - action **Via cascade**.
3. Save and apply.

The “Proxy names” field is not needed for the Via cascade action: the panel
substitutes the managed `cascade-<id>` proxy in the mita config. Other traffic
follows your rules or goes direct.

With All traffic mode, the same `YouTube` rule with Via cascade still matches,
but all other traffic also goes through B. If the `YouTube` rule uses **Direct**,
it overrides the cascade and the site does not use B — this is the most common
source of confusion.

### Which one wins: a rule or the cascade

| Configuration | Where traffic goes |
|---|---|
| `YouTube` → **Direct** | Direct from A, cascade is not used |
| `YouTube` → **Via SOCKS5 germany** | Through germany, not B |
| `YouTube` → **Via cascade** | Through B |
| No rule matched, cascade is All traffic | Through B |
| No rule matched, cascade is Only listed domains/IPs, site is not listed | Direct |
| Cascade is disabled | Direct, unless another rule matches |

User rules in the **Rules** block are evaluated before the automatic cascade
rule. The managed `cascade-<id>` proxy and rule are not editable in the SOCKS5
list; the cascade card owns them.

Only one cascade is active at a time. Other entries may be stored disabled; the
list scrolls when there are more than five cascades.

## Cascade and rules FAQ

### Why is YouTube still direct when the cascade is enabled?

Most likely a `YouTube` rule above it uses Direct or Via SOCKS5. The first match
wins, so the cascade never sees that traffic. Change the rule action to Via
cascade, or disable/remove the rule.

### How is Via cascade different from All traffic?

All traffic adds a catch-all rule for everything that did not match your rules.
Via cascade affects only one specific rule. To use it without an automatic route,
select the Only via rules mode.

### Can different sites use different cascades?

No. Only one cascade is active at a time. For several exits, use multiple SOCKS5
proxies and the Via SOCKS5 action; a cascade is one A → B tunnel.

### What happens if I disable the cascade but a Via cascade rule remains?

The panel will not disable or delete the active cascade while an enabled rule uses
the Via cascade action. First change those rules to Direct, Via SOCKS5 or Block,
or disable those rules, then disable the cascade. This is deliberate: traffic must
not silently go direct.

### If the cascade dies, does traffic go direct?

No. Traffic that should use the cascade fails closed. Direct and Via SOCKS5 rules
above it continue to work as configured. In Only the listed domains and IPs mode,
traffic outside the list still goes direct.

### How is a cascade different from a SOCKS5 proxy?

A SOCKS5 proxy is an external proxy that you add and reference by name in a rule.
A cascade is managed: the panel creates the local mieru client, a systemd unit and
the `cascade-<id>` proxy, and traffic uses an encrypted mieru tunnel. No public
SOCKS5 is exposed between A and B.

## Failover and limitations

- If the connector on A dies, mita does not silently go direct: traffic that
  should use the cascade (the automatic rule or the Via cascade action) fails.
  This is fail-closed behaviour.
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
