# Архитектура

**Русский** · [English](../en/architecture.md)

## Компоненты

```
Браузер
  │ HTTPS/HTTP
  ▼
Noctra UI (Go, один бинарник)
  ├─ SQLite  /etc/noctra-ui/panel.db
  ├─ AES-ключ /etc/noctra-ui/secret.key
  └─ вызов mita CLI ──► демон mita (UDS /var/run/mita/mita.sock) ──► TCP/UDP-порты
```

| Компонент | Роль |
|---|---|
| панель | HTTP-сервер, UI, API, планировщик, SQLite |
| mita | официальный сервер mieru, владеет портами прокси |
| клиенты | Hiddify, семейство Clash, официальный mieru |

## Синхронизация конфигурации

1. Изменения сохраняются в SQLite (`server_config`, `users`).
2. `buildConfig` собирает полный `ServerConfig` для mita:
   - сетевые настройки из `server_config`;
   - активные (включённые, не истёкшие) пользователи с расшифрованными паролями и квотами;
   - только порты включённых транспортов;
   - управляемый egress каскада (локальный SOCKS5 на `127.0.0.1` и правило в конце списка).
3. Панель пишет временный JSON (0600) и выполняет `mita replace config`.
4. Сравнивается «сетевой отпечаток» (порты, listen IP, MTU, DNS, advanced, traffic pattern, исходящие):
   - изменился → `mita stop && mita start`;
   - только пользователи/логирование → `mita reload` (без разрыва соединений).
5. Если прокси не `RUNNING`, вызывается `mita start`. В UI это показывается как **РАБОТАЕТ**.

Валидация выполняется на стороне панели (порты, MTU, длительности, traffic pattern, исходящие) и внутри
mita (`ValidateFullServerConfig`). Если mita не установлен, настройки сохраняются, но применение
сообщает об ошибке.

## Схема БД

| Таблица | Назначение |
|---|---|
| `settings` | язык, тема, публичный адрес, базовый URL, дефолты клиентов и параметры бэкапов |
| `admins` | логин, bcrypt-хеш, флаг смены пароля |
| `users` | логин, AES-GCM пароль, теги, флаги, квоты, срок, токен подписки |
| `server_config` | JSON конфигурации mita (одна строка) |
| `cascades` | каскады A → B: зашифрованная ссылка, локальные порты, маршрут, статус |
| `config_versions` | история конфигураций mita и diff |
| `traffic` | снимки 30-дневного трафика по пользователям |
| `sessions` | хеш токена, CSRF, IP/UA, срок |
| `audit` | действия администратора и системы |
| `login_attempts` | rate-limit входа по IP |

## HTTP-маршруты

| Метод | Путь | Доступ |
|---|---|---|
| GET/POST | `/login` | публичный |
| POST | `/logout` | сессия |
| GET | `/` | админ |
| GET/POST | `/users`, `/users/{id}`, `/users/{id}/{action}` | админ |
| POST | `/users/bulk`, `/users/import`, `/users/export` | админ |
| GET/POST | `/server` | админ |
| GET | `/server/history`, `/server/history/{id}` | админ |
| POST | `/server/history/{id}/rollback` | админ |
| GET/POST | `/outbounds` | админ |
| POST | `/outbounds/cascade`, `/outbounds/cascade/{toggle,delete,test}` | админ |
| GET | `/terminal`, `/terminal/ws` | админ + Origin/WebSocket |
| GET/POST | `/diagnostics`, `/diagnostics/action` | админ |
| GET | `/updates` | админ |
| POST | `/updates/check`, `/updates/check/mieru`, `/updates/install`, `/updates/mieru` | админ |
| GET | `/updates/status`, `/updates/whats-new` | админ |
| GET/POST | `/settings`, `/settings/password` | админ |
| POST | `/settings/monitoring`, `/settings/monitoring/token`, `/settings/updates` | админ |
| GET | `/metrics`, `/api/monitoring` | токен мониторинга |
| GET/POST | `/backups`, `/backups/create`, `/backups/delete`, `/backups/settings`, `/backups/password`, `/backups/restore` | админ |
| GET | `/backups/download/{kind}/{name}` | админ |
| GET | `/lang/{ru,en}`, `/theme/{dark,light}` | сессия/публичный переключатель |
| GET | `/manifest.webmanifest`, `/sw.js`, `/static/*` | публичный |
| GET | `/sub/{token}` и `/sub/{token}/{hiddify,clash,json,links}` | токен пользователя |
| GET | `/api/overview`, `/api/traffic`, `/api/users/{id}/links`, `/api/jobs/{id}` | админ |
| GET | `/healthz` | публичный |

## Подключения, терминал и PWA

- **Подключения** — отдельная страница; SOCKS5-прокси и правила сохраняются в `server_config` как
  структура `egress`, но UI редактирует их полями, без raw-JSON. При сохранении панель валидирует
  имена прокси и порядок правил и применяет конфиг mita. Имя правила и флаг «выключено» — метаданные
  панели; перед передачей в mita они вырезаются, а выключенные правила не отправляются.
- **Каскад** использует отдельную таблицу `cascades` и локальный клиент mieru. Панель создаёт
  `noctra-cascade@<id>.service`, генерирует конфиг с SOCKS5 на `127.0.0.1` и добавляет управляемый
  egress в конец пользовательских правил (кроме режима «Только по правилам»). Действие правила
  `CASCADE` — метаданные панели: при сборке конфига оно превращается в `PROXY cascade-<id>`.
  Одновременно может быть активен один каскад.
- **Терминал** — WebSocket `/terminal/ws`; панель сама открывает SSH-соединение и пересылает
  PTY-поток в xterm.js. Пароли/ключи не сохраняются на сервере; браузерный vault шифруется ключом,
  выданным панелью. Host key проверяется по TOFU.
- **PWA** — `manifest.webmanifest`, `sw.js` и иконки встроены в бинарник. Service worker кэширует
  только `/static/*` и manifest; HTML с авторизацией и API не кэшируются. Установка требует HTTPS.
- **Бэкапы** — архивы `.ncbak` шифруются AES-256-GCM (ключ из пароля через scrypt) и лежат в
  `/var/backups/noctra-ui/{manual,scheduled,pre-update}`. Внутри `panel.db` (без трафика, аудита,
  сессий и login attempts), `secret.key` и `manifest.json` с SHA256. TLS-сертификаты в архив не
  попадают. Восстановление заменяет БД и ключ, затем перезапускает службу и применяет конфиг mita;
  текущий TLS и адрес панели сохраняются/обновляются отдельно.

## Фоновые задачи

Каждые 5 минут панель:

- снимает трафик (`mita get users` → таблица `traffic`) и удаляет записи старше 31 дня;
- отключает истёкших пользователей и при необходимости применяет конфигурацию;
- запускает автоматические бэкапы после 04:00 по расписанию (день / 72 часа / неделя / месяц),
  хранит 3 последние копии; отдельная копия создаётся перед обновлением панели;
- после восстановления из архива применяет конфигурацию mita;
- не обращается к mita, если бинарник отсутствует.

Отдельно при открытии главной и раздела **«Обновления»** панель проверяет релизы панели и mieru
(кэш 15 минут). Результаты используются карточками версий; установка запускается только из
соответствующего окна раздела «Обновления».

## Модель безопасности

- пароль администратора: bcrypt cost 12, принудительная смена при первом входе;
- сессии: случайный 32-байтный токен, в БД SHA-256, срок 12 часов;
- CSRF: токен на сессию в формах и `X-CSRF-Token` для API;
- пароли клиентов: AES-256-GCM с ключом 32 байта (0600), потому что mita хранит только хеши,
  а ссылки должны перегенерироваться;
- бэкапы: AES-256-GCM-архивы с паролем; `secret.key` входит только внутрь зашифрованного архива,
  TLS-приватные ключи не входят никогда;
- rate-limit входа: 10 попыток с IP за 15 минут;
- CSP: только свои скрипты/стили, изображения `self`/`data:` (QR);
- systemd: `PrivateTmp`, `ProtectHome`, root (нужен для установки пакетов и сокета mita).

## Сборка, тесты, запуск

```bash
go build ./...
go test ./...
go vet ./...

# локальный UI без mita
go run ./cmd/noctra-ui --demo --addr 127.0.0.1:2096 --data-dir ./data
```

Demo-режим заменяет mita заглушкой и не трогает систему. Локальная сборка:

```bash
make build-linux   # build/noctra-ui-linux-amd64, -arm64
```

Релизы собираются GitHub Actions по тегу `v*`: workflow прогоняет `go vet`/`go test`, собирает
amd64/arm64 архивы и прикладывает их к Release Assets. Установщик скачивает архив из Release Assets
и проверяет SHA256; готовых бинарников в `dist/` в репозитории нет.

## Ограничения и планы

- одна панель — один управляемый сервер mita; дополнительные серверы в подписке — только
  статические endpoint’ы без управления и health-check (multi-node control plane не реализован);
- нет биллинга, платежей и Telegram-бота;
- одна роль администратора (без ролей);
- traffic pattern — только серверная настройка, в ссылки не попадает.

## Связанные разделы

- [Эксплуатация](operations.md)
- [Настройка](configuration.md)
