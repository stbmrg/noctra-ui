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
| No shell API | the agent supports only health and sync, not arbitrary commands |

The agent port **(2097/tcp by default)** is not a mieru port. Never expose it to the internet.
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

noctra-node init \
  --listen 10.0.0.2:2097 \
  --allow-cidrs 203.0.113.10/32
```

`init` prints:

```text
Config:       /etc/noctra-node/config.json
Listen:       10.0.0.2:2097
Token:        ...
Fingerprint:  sha256:...
```

Keep **Token** and **Fingerprint** for the panel. `/etc/noctra-node/config.json` is root-only.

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
ufw allow from 203.0.113.10 to any port 2097 proto tcp
ufw deny 2097/tcp
```

Replace `203.0.113.10` with the panel's public IP and `10.0.0.2` with the node's private IP. If the
panel and node are connected through WireGuard, use the tunnel address.

## Adding a node in the panel

Open **Nodes → Add node**:

| Field | Example | Meaning |
|---|---|---|
| Name | `Germany` | panel/subscription label |
| Agent URL | `https://10.0.0.2:2097` | private HTTPS agent address |
| Public address | `198.51.100.20` | IP/domain clients connect to |
| Public ports | `42242/tcp, 20200-20210/udp` | mita ports on the node |
| Node token | from `init` | agent secret |
| Certificate SHA256 | `sha256:...` | certificate pin |
| Include in subscription | yes | add the node to new subscriptions |

After saving, click **Check**, then **Sync**. The panel generates a separate password for every
active user on this node and sends the list to the agent.

Public ports must match mita on the node, and MTU, multiplexing and traffic pattern must be compatible
with the current server, otherwise the client cannot connect. The panel synchronises users, but
**does not change network ports, egress or cascades** on the remote server.

## Synchronisation

The panel sends the full list of active users:

- username;
- a generated password **for this node only**;
- quotas;
- private/loopback IP permissions.

The list replaces users configured manually on the node. If the server has users outside the panel,
move them into the panel before syncing.

Disabled and expired users are omitted and removed from the node. Sync runs after user changes, on
the manual button and periodically in the background. Changing the local password deletes the old
per-node passwords; clients receive new ones after synchronisation.

Clearing **Include in subscription** only excludes the node from new subscriptions and background
sync; users on the server itself remain.

**Revoke users** sends an empty list, stops mita on the node, excludes the node from the subscription
and deletes its per-node passwords. Enabling the node again creates fresh passwords during sync. This
disconnects clients that still hold an old configuration. Removing a node from the panel does not
itself revoke users on the server.

## Subscriptions

- Clash/mihomo and Hiddify receive managed nodes together with the current server and `AUTO`.
- Each node uses its own password in the profile.
- `client.json` creates separate profiles when passwords differ; switching is manual.
- The short Hiddify link and `mierus://` describe the current server only.
- A standard `mieru://` link combines servers only when passwords are identical. Use Clash/Hiddify for
  managed nodes.

## Limits

- the user set is global: every active user is sent to every enabled node; per-node user selection
  is not implemented yet;
- network ports and traffic pattern are configured locally on the node;
- the panel does not sync egress, cascades or mita updates;
- quotas and traffic are counted on each node separately; the panel does not aggregate them, so the
  limit is not global across all nodes;
- the panel does not manage the server over SSH;
- an unreachable agent marks the node offline, but already issued client configurations may keep
  working;
- a compromised node sees its own per-node passwords and the user list, but not other nodes'
  addresses or tokens.

## Troubleshooting

| Symptom | Check |
|---|---|
| `offline` | `systemctl status noctra-node`, port 2097, firewall, panel IP in `--allow-cidrs` |
| `certificate fingerprint mismatch` | fingerprint from `noctra-node init` and the panel field |
| `unauthorized` | token in the panel and `/etc/noctra-node/config.json` |
| `connection refused` | agent listen address and private network |
| sync failed | `journalctl -u noctra-node -n 100`, mita and its config |
| user missing | user is active in the panel, sync completed, node has no error |

After rotating a token or certificate, update the values in the panel. For a full rotation run
`noctra-node init --force` and copy the new values into the panel.
