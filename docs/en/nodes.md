# Managed nodes

[Русский](../ru/nodes.md) · **English**

The **Nodes** section manages users on several mita servers from one panel. It does not use SSH
and never sends one node's data to another.

## Architecture

```text
Browser → Noctra UI (panel, SQLite)
               │ HTTPS + node token + certificate pinning
               ├── noctra-node on server A → mita A
               ├── noctra-node on server B → mita B
               └── noctra-node on server C → mita C

Client → mita A/B/C directly over mieru
```

- The panel stores the node list and sends an agent only its user list.
- The agent applies that list to local mita and returns status.
- Clients connect to mita directly; the agent is never in a client subscription.
- Connect the agent manually with a token or with a one-time code from the panel.
- A node does not receive another node's address, token or passwords.
- The client subscription, by contrast, contains the public addresses of all enabled nodes; failover
  needs them. The client sees those addresses, but another node's agent does not.

## Security

| Mechanism | Purpose |
|---|---|
| Per-node token | every node has its own secret, sent only in an HTTPS header |
| SHA256 pinning | the panel accepts only the exact agent certificate |
| `--allow-cidrs` | the agent accepts connections only from panel IP/CIDR |
| Private listen | the agent binds a private IP or loopback, not the public interface |
| Per-node passwords | every user has a different password on each node; compromising A does not grant B |
| AES-256-GCM | node tokens and passwords are encrypted in `panel.db` |
| One-time code | the enrollment code lives for 15 minutes, is stored as SHA-256 and can be used once |
| Rate limit | public agent enrollment is limited by IP and does not reveal whether a code exists |
| No shell API | the agent supports only health and sync, not arbitrary commands |

The agent port is **chosen by you** during `noctra-node init`; it is not a mieru port. Never expose it to the internet.
Allow it only from the panel IP, preferably over a private network, WireGuard or firewall.

The agent runs as root because it must change mita's configuration. Restrict access to the server,
never give the agent port to users and never reuse one token on several nodes.

## Installing the agent

Every extra server needs `mita` and the `noctra-node` binary from the release archive. The panel does
not install them over SSH.

```bash
# on the node, as root
tar -xzf noctra-ui-linux-amd64.tar.gz
install -m 0755 noctra-node /usr/local/bin/noctra-node
```

Then choose one of the two connection methods.

### Method 1 — token from the node

```bash
noctra-node init \
  --listen 10.0.0.2:8443 \
  --allow-cidrs 203.0.113.10/32
```

`init` prints:

```text
Config:       /etc/noctra-node/config.json
Listen:       10.0.0.2:8443
Token:        ...
Fingerprint:  sha256:...
```

In the panel choose **“Paste an existing token”** and copy **Token** and **Fingerprint** into the
form. `/etc/noctra-node/config.json` is root-only.

### Method 2 — one-time code

1. Fill in the node form, choose **“One-time code”** and save.
2. The panel shows a code and a ready command. The code is valid for **15 minutes**, stored only as
   SHA-256 and can be used once.
3. Run the command on the node:

```bash
noctra-node init \
  --panel https://panel.example.com \
  --code XXXX-XXXX-XXXX-XXXX \
  --listen 10.0.0.2:8443 \
  --allow-cidrs 203.0.113.10/32
```

The agent registers with the panel, receives a permanent token and reports its certificate
fingerprint. No manual `Token`/`Fingerprint` copying is needed. The panel must be reachable from the
node over HTTPS; for a self-signed panel certificate add `--panel-ca /path/to/ca.crt`.
The code in a command line may be visible to local users through `ps` and remains in shell history —
run the command immediately and clear history if this matters.

After `init`, start the service and click **Check**, then **Sync** in the panel.

Create the service:

```bash
cat > /etc/systemd/system/noctra-node.service <<'EOF'
[Unit]
Description=Noctra node agent
After=network-online.target mita.service

[Service]
ExecStart=/usr/local/bin/noctra-node serve --config /etc/noctra-node/config.json
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --now noctra-node
```

Firewall example for ufw:

```bash
ufw allow from 203.0.113.10 to any port 8443 proto tcp
ufw deny 8443/tcp
```

Replace `203.0.113.10` with the panel's public IP and `10.0.0.2` with the node's private IP. If the
panel and node are connected through WireGuard, use the tunnel address.

## Adding a node in the panel

Open **Nodes → Add node**:

| Field | Example | Meaning |
|---|---|---|
| Name | `Germany` | panel/subscription label |
| Agent URL | `https://10.0.0.2:8443` | private HTTPS agent address |
| Public address | `198.51.100.20` | IP/domain clients connect to |
| Public ports | `42242/tcp, 20200-20210/udp` | mita ports; applied during sync |
| MTU | `1400` | mita MTU on the node |
| User access | all / selected | who can use this node |
| Traffic pattern | off | optional mita traffic pattern on the node |
| Connection method | manual / one-time code | how the agent receives its permanent token |
| Node token | from `init` | needed only for manual setup |
| Certificate SHA256 | `sha256:...` | manual setup; filled automatically for a one-time code |
| Include in subscription | yes | add the node to new subscriptions |

For manual setup, click **Check**, then **Sync** after saving. For a one-time code, the panel shows the
code and command; after `noctra-node init` and starting the service, click **Check** and **Sync**. The
panel applies ports, MTU and traffic pattern, creates a separate password for selected users and sends
the list to the agent.

Ports and traffic pattern must be compatible with the current server, otherwise the client cannot
connect. The panel synchronises **ports, MTU and traffic pattern**, but **does not change egress or
cascades** on the remote server.

## User access

A node supports two modes:

- **All active users** — every active panel user is sent to the node;
- **Only selected users** — only ticked users are sent to the node.

The mode is set in the node form. With “only selected”, node A does not receive a user that is intended
only for node B. This reduces the data on each node and the impact of a node compromise. The password
is still generated separately for every node. Unticking a user deletes its per-node password; ticking
it again creates a new one.

## Synchronisation

The panel sends users according to the access mode:

- username;
- a generated password **for this node only**;
- quotas;
- private/loopback IP permissions.

The list replaces users configured manually on the node. If the server has users outside the panel,
move them into the panel before syncing.

If “only selected” has no ticked users, sync clears the user list and stops mita on the node.

Disabled and expired users are omitted and removed from the node. Sync runs after user changes, on
the manual button and periodically in the background. Changing the local password deletes the old
per-node passwords; clients receive new ones after synchronisation.

Clearing **Include in subscription** only excludes the node from new subscriptions and background
sync; users on the server itself remain.

**Revoke users** sends an empty list, stops mita on the node, excludes the node from the subscription
and deletes its per-node passwords. Enabling the node again creates fresh passwords during sync. This
disconnects clients that still hold an old configuration. Removing a node from the panel does not
itself revoke users on the server.

## Network settings

The node form sets:

- public mita ports;
- MTU (0 or 1280–1400);
- optional traffic pattern.

On save and sync the agent applies them to the local mita configuration. Changing ports or traffic
pattern restarts mita. Egress, cascades and DNS on the node are not changed. Update `noctra-node` to
0.9.2+: an older agent cannot apply network fields or one-time codes.

Nodes created before 0.9.1 are treated as having no applied network settings: background sync keeps
their local configuration until the node form is saved once. This protects existing installations from
accidentally clearing a traffic pattern.

## Health check and stale-node exclusion

The panel periodically checks the agent and mita. A node is healthy when:

- it is included in the subscription;
- the last check succeeded;
- status is `online`;
- the check is no older than 15 minutes.

An offline or stale node is **omitted from new subscription responses**. Clients with an existing
configuration may keep trying it. The **Check** button refreshes the status manually; background sync
updates it automatically.

## Subscriptions

- Clash/mihomo and Hiddify receive managed nodes together with the current server and `AUTO`.
- A node is omitted from a user's new subscription when the user is not selected for it or the node
  has no fresh successful health check.
- Each node uses its own password in the profile.
- `client.json` creates separate profiles when passwords differ; switching is manual.
- The short Hiddify link and `mierus://` describe the current server only.
- A standard `mieru://` link combines servers only when passwords are identical. Use Clash/Hiddify for
  managed nodes.

## Limits

- user access is controlled per node with the all/selected mode;
- the panel syncs ports, MTU and traffic pattern, but not egress, cascades or mita updates;
- quotas and traffic are counted on each node separately; the panel does not aggregate them, so the
  limit is not global across all nodes;
- the panel does not manage the server over SSH;
- an unreachable agent marks the node offline, but already issued client configurations may keep
  working;
- a compromised node sees its own per-node passwords and the selected user list, but not other
  nodes' addresses or tokens.

## Troubleshooting

| Symptom | Check |
|---|---|
| `offline` | `systemctl status noctra-node`, the agent port you chose, firewall, panel IP in `--allow-cidrs` |
| `certificate fingerprint mismatch` | fingerprint from `noctra-node init` and the panel field |
| `unauthorized` | token in the panel and `/etc/noctra-node/config.json` |
| `connection refused` | agent listen address and private network |
| sync failed | `journalctl -u noctra-node -n 100`, mita and its config |
| user missing | user is active in the panel, sync completed, node has no error |
| `invalid or expired enrollment code` | code expired or was used; generate a new one in the panel |
| `panel URL must be https://host` | panel base URL must be HTTPS and reachable from the node |
| `x509: certificate signed by unknown authority` | add `--panel-ca /path/to/ca.crt` |
| `too many enrollment attempts` | wait 10 minutes or use another panel IP |

After rotating a token or certificate, update the values in the panel. For a full rotation run
`noctra-node init --force` and copy the new values into the panel. For a one-time code use a new code:
the old one is invalid after successful enrollment.

## Statuses and revisions

| Status | Meaning |
|---|---|
| `online` | the agent confirms mita `RUNNING` and active systemd |
| `degraded` | the agent is reachable but mita is stopped or unknown |
| `offline` | the agent is unreachable (network, token, certificate) |

The panel sends `desired_revision` — a hash of the snapshot being applied (users and network).
The agent returns `applied_revision`; when they differ, the node card shows a **“not delivered”**
badge. Sync is idempotent: it fully replaces the user list and network settings. If a change
arrives while a sync wave is running, the panel runs an extra pass; the 5-minute background tick
is an additional safety net.

## Commit-confirm and rollback

Changing ports, MTU or traffic pattern opens a 10-minute confirmation window. Without an explicit
confirmation the panel restores the previous network and re-syncs the node. A “Roll back” button is
available immediately after applying. While the window is open both buttons are shown on the node
card. This protects against losing access because of a port mistake.

## Network rollout to all nodes (test node)

The “Roll network settings to all nodes” card applies the same ports and MTU sequentially:

1. test node (canary): sync, `mita RUNNING` check and TCP port probe from the panel host;
2. on success — the remaining enabled nodes;
3. on failure the test node is reverted immediately and the rollout stops.

MTU may be left empty; every node keeps its current value then.

Every node gets its own confirmation window. Traffic pattern is not changed by a rollout.

## Node check (diagnostic passport)

The “Diagnose” button on a node card runs the stages: agent reachable → mita running →
revision applied → user count matches → TCP ports reachable from the panel host. The check runs
from the panel and does not change anything on the node; success does not guarantee reachability
from other networks.

> Quotas and traffic are counted separately on every server and are not aggregated: “100 GB” is
> a per-server limit, not a cluster-wide total.
