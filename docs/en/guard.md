# IP limits

The panel ships two independent mechanisms. Both are **off by default** and change nothing
until enabled in **Settings → IP limits**.

## Subscription guard

Counts from how many **unique IPs** a user's subscription is fetched within a time window.
It is a leak signal: an honest client refreshes the subscription from one or two addresses,
dozens of addresses usually mean the token went public.

- **Collection.** When the guard is on, every `/sub/<token>` request (and subscription format)
  is counted. IPs are never stored in plain text: SQLite keeps an HMAC hash and rows are
  deleted after 7 days. While the guard is off nothing is recorded; there is no retroactive
  history.
- **Window and limit.** Defaults: 5 unique IPs per 24 hours. Limit (1–100) and window
  (1–168 h) are configurable.
- **Actions.** `Notify only` (default) or `Suspend access`. Suspension disables the user in the
  mieru config and syncs managed nodes; the user page shows the deadline.
- **Automatic restore.** If the unique-IP count is still above the limit when the pause ends,
  it is extended; otherwise access returns. Manual enable/disable by an administrator clears
  the guard state so automation never fights manual actions.
- **Exceptions.** IP/CIDR list whose requests are ignored (for example monitoring).
- **NAT/CGNAT.** Several devices behind one address count as one IP; IPv6 is grouped by /64
  because privacy addresses rotate inside a /64 on a single device.

Important: this is **not** a concurrent-connection limit. mieru 3.40 does not expose the
“user ↔ active session IP” mapping, so a true per-user concurrent IP/session limit is not
available without changing mieru. The subscription guard is the only correct signal the
panel can observe today.

## Global IP limit (nftables)

A server-wide limit on unique addresses connecting to the mieru ports. It is not tied to a
user: it protects the host from address floods and resource exhaustion.

- **Modes.** `Monitor only` counts unique IPs and notifies on excess. `Enforce with nftables`
  additionally installs rules.
- **How it works.** The panel creates a dedicated `inet noctra_guard` table with two dynamic
  sets (`sources4`, `sources6`) and an input chain. A new IP is added to a set with a timeout;
  when the set is full (the limit), the update fails and the new connection is rejected.
  The limit applies separately to the IPv4 and IPv6 sets (up to N addresses in each).
  Entries expire on a timer and free slots. Established connections are untouched, and the
  panel/SSH are not affected: rules match only the mieru ports.
- **Confirmation.** Enabling requires checking “I understand the risks and confirm enabling”;
  without it the settings are not saved.
- **Status.** The card shows the mieru ports, the current unique-IP count for the window,
  whether `nft` is available, whether rules are applied and the last error.
- **Disabling.** Unchecking removes the whole `noctra_guard` table; other firewall rules are
  never touched.
- **Requirements.** Linux with nftables and root for the panel service (the standard Noctra UI
  install). Without `nft` the enforce mode is unavailable; monitoring still works.

Manual check: `nft list table inet noctra_guard`.

## Disabling and restoring access

- Turn the subscription guard off: uncheck and save — every user suspended by the guard is
  restored immediately.
- Turn the global limit off: uncheck and save — the nftables table is removed.
- A user suspended by the subscription guard is visible on their page (banner with the IP count
  and deadline). The “Enable” button in the header clears the suspension.

## Limitations

- No active-connection-to-user mapping (mieru 3.40) — see above.
- NAT/CGNAT and IPv6 rotation may cause false positives; start in notify mode.
- The global limit is collected on the panel host; managed nodes need a separate collector
  (work in progress).
