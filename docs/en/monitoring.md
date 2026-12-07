# Monitoring

The panel exposes metrics for Prometheus and Zabbix. Enable monitoring in **Settings → Monitoring**;
the endpoints are unavailable without a token.

## Endpoints

| URL | Format | Authorization |
|---|---|---|
| `/metrics` | Prometheus text | `Authorization: Bearer <token>` |
| `/api/monitoring` | JSON | `Authorization: Bearer <token>` |

A token is created when monitoring is enabled. **New token** rotates it; the old token stops working
immediately.

```bash
TOKEN='...'
curl -fsS -H "Authorization: Bearer $TOKEN" https://panel.example.com/metrics
curl -fsS -H "Authorization: Bearer $TOKEN" https://panel.example.com/api/monitoring | jq
```

## Metrics

- `noctra_up` — panel is up;
- `noctra_build_info` — version;
- `noctra_mita_installed`, `noctra_mita_up`;
- `noctra_users_total`, `noctra_users_enabled`;
- `noctra_traffic_1d_bytes`, `noctra_traffic_30d_bytes`;
- `noctra_cert_expiry_seconds`;
- `noctra_backup_last_ok`, `noctra_backup_last_run_timestamp_seconds`, `noctra_backup_age_seconds`;
- `noctra_nodes_total`, `noctra_nodes_online`, `noctra_nodes_degraded`, `noctra_nodes_offline`,
  `noctra_nodes_drift` (enabled nodes with undelivered changes);
- `noctra_panel_update_available{channel="stable|beta"}`, `noctra_mita_update_available`;
- `noctra_metrics_generated_timestamp_seconds`.

Every metric carries `# HELP` and `# TYPE`, so it imports into Prometheus cleanly.

### Local listener

`--local-addr 127.0.0.1:2088` starts a separate loopback listener with `/healthz`, `/metrics` and
`/api/monitoring` **without a token** — for a Zabbix agent or Prometheus on the same host. Never bind
it to a public interface: loopback and the firewall are the only protection.

## Prometheus

```yaml
scrape_configs:
  - job_name: noctra-ui
    scheme: https
    metrics_path: /metrics
    bearer_token: "TOKEN"
    static_configs:
      - targets: ["panel.example.com:2096"]
```

## Zabbix

Import [`zabbix_noctra_ui.yaml`](../monitoring/zabbix_noctra_ui.yaml) into Zabbix 6.4+.
Set the macros:

- `{$NOCTRA_URL}` — for example `https://panel.example.com`;
- `{$NOCTRA_TOKEN}` — the token from the panel settings.

The template uses an HTTP agent against `/api/monitoring` and includes items for mita, users, traffic,
certificate, backup, updates and node state (online/degraded/offline, undelivered changes), plus
“mita down”, “backup failed”, “node offline”, “node degraded”, “mita update” and “backup older than
48 hours” triggers.

## Check

```bash
curl -fsS -o /dev/null -w '%{http_code}\n' \
  -H "Authorization: Bearer $TOKEN" https://panel.example.com/metrics
```

`200` means success. `403` means an invalid token or monitoring is disabled.
