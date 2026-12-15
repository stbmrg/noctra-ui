# CLI

Бинарник `noctra-ui` — не только веб-панель: основные действия доступны из терминала. Запускайте от root (`sudo noctra-ui ...`), потому что база и ключ лежат в `/etc/noctra-ui` (0700).

Общие флаги: `--data-dir DIR` (по умолчанию `/etc/noctra-ui` или `$NOCTRA_DATA_DIR`), `--mita-bin PATH` (по умолчанию `/usr/bin/mita` или `$NOCTRA_MITA_BIN`).

## status / doctor

`noctra-ui status [--json]` (синоним `noctra-ui doctor`) проверяет:

- базу `panel.db`, службу панели и TLS (self-signed / HTTP);
- mita: наличие, версию, systemd-службу и состояние прокси;
- пользователей (активных и всего);
- выход: режим (напрямую или WARP), WARP-интерфейс и фактический exit IP (запрос к `cdn-cgi/trace` от имени `mita`).

`--json` печатает объект с полями `status` (`ok`/`warn`/`fail`), `exit_code`, `version`, `data_dir`, `panel_url`, `mita_version`, `mita_status`, `users_total`, `users_active`, `exit_mode`, `exit_ip`, `warp`, `checks[]` и `generated_at`.

Коды выхода:

| Код | Значение |
|---|---|
| `0` | всё в порядке |
| `1` | есть предупреждения (например, self-signed сертификат, нет активных пользователей) |
| `2` | есть ошибки (служба не работает, mita недоступна, WARP включён, но трафик не через WARP и т.п.) |
| `3` | ошибка аргументов |

## show

`noctra-ui show <user> [--format link|hiddify|links|json|mihomo|singbox] [--copy] [--host HOST]`

| Формат | Что печатает |
|---|---|
| `link` (по умолчанию) | официальная ссылка `mierus://` |
| `hiddify` | ссылка `mieru://` для Hiddify |
| `links` | обе ссылки |
| `json` | `client.json` официального клиента mieru |
| `mihomo` (он же `clash`) | YAML-профиль mihomo / Clash Meta |
| `singbox` | JSON-профиль sing-box |

`--copy` (он же `--osc52`) выводит OSC52-последовательность для копирования результата в буфер обмена терминала (поддерживается в iTerm2, Kitty, WezTerm, Windows Terminal и других клиентах). `--host` переопределяет публичный адрес сервера (иначе берётся `public_host` из настроек или первый глобальный IPv4).

## user

| Команда | Действие |
|---|---|
| `noctra-ui user list [--json]` | список пользователей |
| `noctra-ui user add <username> [--password PW] [--quota 50GB] [--days 30] [--note TEXT] [--tags TEXT] [--expires YYYY-MM-DD] [--disabled] [--dry-run]` | создать пользователя; без `--password` пароль генерируется и печатается один раз |
| `noctra-ui user del <username> [--dry-run]` | удалить пользователя и его node-credentials |
| `noctra-ui user passwd <username> [--password PW] [--dry-run]` | сменить пароль (по умолчанию генерируется новый) |
| `noctra-ui user quota <username> <SIZE\|off> [--days N] [--dry-run]` | установить квоту (`50GB`, `500MB`, число = ГБ) или снять её (`off`) |
| `noctra-ui user show <username> ...` | то же, что `noctra-ui show` |

Квота действует только вместе с окном в днях: для новой квоты `--days` по умолчанию `30`. После каждого изменения конфигурация mita пересобирается и применяется (с перезапуском или reload, как в панели); если `mita` не установлена, пользователь всё равно сохраняется в базе, а команда предупреждает об этом. Изменения через CLI применяются к локальному серверу mita; managed-ноды синхронизируются панелью при следующем изменении через веб-интерфейс или кнопкой «Синхронизировать» в разделе «Ноды».

`--dry-run` поддерживается всеми изменяющими командами: печатает план и не трогает базу и mita.

Мутирующие команды и интерактивное меню (`sudo noctra-ui` без аргументов) берут неблокирующую блокировку `/etc/noctra-ui/operation.lock`: если другая операция уже выполняется, команда завершится ошибкой «another noctra-ui operation is already running».

## Примеры

```bash
sudo noctra-ui status
sudo noctra-ui status --json | jq .status
sudo noctra-ui show alice --copy
sudo noctra-ui show alice --format mihomo > alice.yaml
sudo noctra-ui user add alice --quota 50GB --days 30
sudo noctra-ui user quota alice 100GB --days 30
sudo noctra-ui user passwd alice
sudo noctra-ui user del alice --dry-run
```
