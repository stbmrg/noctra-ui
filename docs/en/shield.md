# Scanner Shield

Protection against mass scanners and active probing. It lives entirely in the panel:
mieru and subscriptions are untouched, clients notice nothing.

## How it works

1. On the **first panel start** a unique trap-port set is generated for this installation:
   a random count from 15 to 30, random numbers in 20000–65000. The ports are stored in the
   settings and never overlap mieru ports, the panel port, SSH or already used ports.
2. The panel creates a dedicated nftables table `inet noctra_shield`:
   - the kernel records the source IP of anyone touching a trap port in `scanners4/scanners6`
     (observation only, no drop);
   - in ban mode the IP goes into `banned4/banned6` and is dropped **only on the mieru and trap
     ports**. The panel, SSH and other traffic are not affected.
3. Every 30 seconds the panel reads the sets, bans new scanners, writes audit rows and sends a
   Telegram notification (the “Scanner Shield” event).
4. Traps must stay closed. If a trap port is later taken by mieru, the panel or another
   service, the shield **disables itself** and alerts the administrator so real clients are
   never banned by mistake.

A normal client never connects to random closed ports, so false positives are practically
impossible.

## Settings

**Settings → Scanner Shield**:

| Parameter | Default | Meaning |
|---|---|---|
| Mode | monitor only | “monitor” counts and notifies; “ban” blocks scanners |
| Detection window | 10 minutes | how long a scanner entry lives in the set |
| Ban duration | 24 hours | how long an IP is blocked |
| Exceptions | loopback | IP/CIDR that are never banned; the admin's current IP is added on enable |
| Trap ports | 15–30 random | generated at install; “Regenerate ports” is available only while the shield is off |

Enabling requires an explicit confirmation after the warning. The nftables table exists only
while the shield is enabled.

## Unban

The card shows current scanners, the number of bans and the banned addresses with their
remaining time. A single IP or all of them can be unbanned. Unban also clears the scanner
entry; otherwise the next tick would ban the address again.

## Limitations

- Traps catch **mass scanners and range sweeps**. Targeted probing of the real mieru ports is
  indistinguishable from clients and is not detected here.
- If a cloud firewall drops packets before they reach the host, the traps never see them;
  normal inbound access at the host level is required.
- Bans do not protect against IP/range blocking by DPI; this is anti-noise and anti-scanning,
  not a replacement for port hopping and the traffic pattern.
- Trap ports are unique per installation but are not a secret from the server's root
  administrator.
