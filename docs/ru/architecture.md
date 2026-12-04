# Архитектура

**Русский** · [English](../en/architecture.md)

## Компоненты

```
Браузер
  │ HTTPS/HTTP
  ▼
Noctra UI (Go, один бинарник)
  ├─ SQLite  /etc/mieru-panel/panel.db
  ├─ AES-ключ /etc/mieru-panel/secret.key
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
   - только порты включённых транспортов.
3. Панель пишет временный JSON (0600) и выполняет `mita replace config`.
4. Сравнивается «сетевой отпечаток» (порты, listen IP, MTU, DNS, advanced, traffic pattern, egress):
   - изменился → `mita stop && mita start`;
   - только пользователи/логирование → `mita reload` (без разрыва соединений).
5. Если прокси не `RUNNING`, вызывается `mita start`.

Валидация выполняется на стороне панели (порты, MTU, длительности, traffic pattern, egress) и внутри
mita (`ValidateFullServerConfig`). Если mita не установлен, настройки сохраняются, но применение
сообщает об ошибке.

## Схема БД

| Таблица | Назначение |
|---|---|
| `settings` | язык, тема, публичный адрес, базовый URL, дефолты клиентов |
| `admins` | логин, bcrypt-хеш, флаг смены пароля |
| `users` | логин, AES-GCM пароль, флаги, квоты, срок, токен подписки |
| `server_config` | JSON конфигурации mita (одна строка) |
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
| GET/POST | `/server` | админ |
| GET/POST | `/diagnostics`, `/diagnostics/action`, `/diagnostics/install` | админ |
| GET/POST | `/settings`, `/settings/password` | админ |
| GET | `/sub/{token}` и `/sub/{token}/{hiddify,clash,json,links}` | токен пользователя |
| GET | `/api/overview`, `/api/traffic`, `/api/users/{id}/links`, `/api/jobs/{id}` | админ |
| GET | `/healthz` | публичный |

## Фоновые задачи

Каждые 5 минут панель:

- снимает трафик (`mita get users` → таблица `traffic`) и удаляет записи старше 31 дня;
- отключает истёкших пользователей и при необходимости применяет конфигурацию;
- не обращается к mita, если бинарник отсутствует.

## Модель безопасности

- пароль администратора: bcrypt cost 12, принудительная смена при первом входе;
- сессии: случайный 32-байтный токен, в БД SHA-256, срок 12 часов;
- CSRF: токен на сессию в формах и `X-CSRF-Token` для API;
- пароли клиентов: AES-256-GCM с ключом 32 байта (0600), потому что mita хранит только хеши,
  а ссылки должны перегенерироваться;
- rate-limit входа: 10 попыток с IP за 15 минут;
- CSP: только свои скрипты/стили, изображения `self`/`data:` (QR);
- systemd: `PrivateTmp`, `ProtectHome`, root (нужен для установки пакетов и сокета mita).

## Сборка, тесты, запуск

```bash
go build ./...
go test ./...
go vet ./...

# локальный UI без mita
go run ./cmd/mieru-panel --demo --addr 127.0.0.1:2096 --data-dir ./data
```

Demo-режим заменяет mita заглушкой и не трогает систему. Релизные бинарники собираются:

```bash
make build-linux   # build/mieru-panel-linux-amd64, -arm64
```

Установщик скачивает `dist/v<версия>/mieru-panel-linux-<arch>.tar.gz` и проверяет SHA256.

## Ограничения и планы

- одна панель — один сервер mita;
- нет биллинга, платежей и Telegram-бота;
- одна роль администратора (без ролей);
- traffic pattern — только серверная настройка, в ссылки не попадает.

## Связанные разделы

- [Эксплуатация](operations.md)
- [Настройка](configuration.md)
