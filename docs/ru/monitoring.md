# Мониторинг

Панель отдаёт метрики для Prometheus и Zabbix. Мониторинг включается в **Настройки → Мониторинг**;
без токена эндпоинты недоступны.

## Эндпоинты

| URL | Формат | Авторизация |
|---|---|---|
| `/metrics` | Prometheus text | `Authorization: Bearer <token>` |
| `/api/monitoring` | JSON | `Authorization: Bearer <token>` |

Токен создаётся при включении мониторинга. Кнопка **Новый токен** перевыпускает его; старый токен
сразу перестаёт работать.

```bash
TOKEN='...'
curl -fsS -H "Authorization: Bearer $TOKEN" https://panel.example.com/metrics
curl -fsS -H "Authorization: Bearer $TOKEN" https://panel.example.com/api/monitoring | jq
```

## Метрики

- `noctra_up` — панель работает;
- `noctra_build_info` — версия;
- `noctra_mita_installed`, `noctra_mita_up`;
- `noctra_users_total`, `noctra_users_enabled`;
- `noctra_traffic_1d_bytes`, `noctra_traffic_30d_bytes`;
- `noctra_cert_expiry_seconds`;
- `noctra_backup_last_ok`, `noctra_backup_last_run_timestamp_seconds`, `noctra_backup_age_seconds`;
- `noctra_nodes_total`, `noctra_nodes_online`, `noctra_nodes_degraded`, `noctra_nodes_offline`,
  `noctra_nodes_drift` (включённые ноды с неприменёнными изменениями);
- `noctra_panel_update_available{channel="stable|beta"}`, `noctra_mita_update_available`;
- `noctra_metrics_generated_timestamp_seconds`.

Все метрики отдаются с `# HELP` и `# TYPE`, поэтому корректно импортируются в Prometheus.

### Локальный листенер

Флаг `--local-addr 127.0.0.1:2088` поднимает отдельный loopback-листенер с `/healthz`, `/metrics`
и `/api/monitoring` **без токена** — для Zabbix-агента или Prometheus на том же хосте. Не выставляйте
его на публичный интерфейс: защита — только loopback и firewall.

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

Импортируйте шаблон [`zabbix_noctra_ui.yaml`](../monitoring/zabbix_noctra_ui.yaml) в Zabbix 6.4+.
Задайте макросы:

- `{$NOCTRA_URL}` — например `https://panel.example.com`;
- `{$NOCTRA_TOKEN}` — токен из настроек панели.

Шаблон использует HTTP agent к `/api/monitoring` и содержит items для mita, пользователей, трафика,
сертификата, бэкапа, обновлений и состояния нод (online/degraded/offline, неприменённые изменения),
а также триггеры «mita down», «backup failed», «node offline», «node degraded», «mita update» и
«бэкап старше 48 часов».

## Проверка

```bash
curl -fsS -o /dev/null -w '%{http_code}\n' \
  -H "Authorization: Bearer $TOKEN" https://panel.example.com/metrics
```

Ожидается `200`. `403` означает неверный токен или выключенный мониторинг.
