# Архитектура Mieru Panel

## Компоненты

| Компонент | Роль |
|---|---|
| `mieru-panel` | HTTP-сервер, UI, API, планировщик, SQLite |
| `mita` | Официальный прокси-сервер mieru (Linux) |
| `systemd` | Автозапуск панели и mita |
| SQLite | Пользователи, настройки, сессии, аудит, история трафика |

## Поток данных

```
Браузер
  │ HTTPS/HTTP
  ▼
mieru-panel ──► SQLite (/etc/mieru-panel/panel.db)
  │                 ▲
  │                 └── история трафика (каждые 5 минут)
  │
  └── exec mita CLI ──► mita daemon (UDS /var/run/mita/mita.sock) ──► TCP/UDP порты mieru
```

## Синхронизация конфигурации

1. Пользователь меняет настройки в UI.
2. Панель сохраняет их в SQLite (`server_config`, `users`).
3. `buildConfig()` собирает полный `ServerConfig` для mita:
   - `portBindings`, `listenIPAddress`, `mtu`, `dns`, `advancedSettings`, `trafficPattern`, `egress`
     берутся из `server_config`;
   - `users` — только включённые и не истёкшие, с расшифрованными паролями и квотами.
   - порты выключенного транспорта (TCP или UDP) в конфиг не попадают; минимум один транспорт
     и минимум один порт у каждого включённого транспорта обязательны (проверяется и в UI, и на сервере).
4. Панель вызывает `mita replace config <tmp>` (0600).
5. Сравнивается «сетевой отпечаток» (`portBindings`, MTU, DNS, advanced, traffic pattern, egress):
   - изменился → `mita stop && mita start`;
   - только пользователи/логирование → `mita reload` (без разрыва соединений).
6. Если прокси не RUNNING — выполняется `mita start`.

Ошибки mita возвращаются в UI и пишутся в аудит; конфигурация панели при этом уже сохранена,
чтобы администратор мог исправить настройки и применить повторно.

## Схема БД

| Таблица | Назначение |
|---|---|
| `settings` | Язык, тема, публичный адрес, базовый URL, дефолты клиентов |
| `admins` | Логин, bcrypt-хеш, флаг смены пароля |
| `users` | Логин, AES-GCM пароль, флаги, квоты, срок, токен подписки |
| `server_config` | JSON конфигурации mita (единственная строка id=1) |
| `traffic` | Снимки 30-дневного трафика по пользователям |
| `sessions` | Хеш токена, CSRF, IP/UA, срок |
| `audit` | Действия администратора и системы |
| `login_attempts` | Rate-limit входа по IP |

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

## Безопасность

- Пароль администратора — bcrypt cost 12; при первом запуске генерируется 18-символьный пароль.
- Сессии: случайный 32-байтный токен, в БД только SHA-256; cookie HttpOnly, SameSite=Lax, Secure при TLS.
- CSRF: токен в сессии, hidden-поле/заголовок `X-CSRF-Token`, проверка на всех POST.
- Шифрование паролей пользователей: AES-256-GCM, ключ `secret.key` 0600.
- Rate-limit входа: 10 попыток / 15 минут на IP.
- CSP: только собственные скрипты и стили; изображения `self` и `data:` (QR).
- systemd: `PrivateTmp`, `ProtectHome`, запуск от root (требуется для `dpkg`/`rpm` и UDS mita).

## Установка mita

`mita.InstallMita`:

1. Определяет пакетный менеджер (`/etc/os-release`) и архитектуру (`runtime.GOARCH`).
2. Узнаёт последнюю версию через GitHub API (или использует указанную).
3. Скачивает `.deb`/`.rpm` (10 минут таймаут).
4. `dpkg -i` или `rpm -Uvh --force`.
5. `systemctl daemon-reload && systemctl enable --now mita`.

Лог установки транслируется в UI через job-поллинг.

## Фоновые задачи

Каждые 5 минут:

- снимок трафика (`mita get users` → таблица `traffic`), очистка старше 31 дня;
- отключение истёкших пользователей и применение конфигурации;
- `mita` не опрашивается, если бинарник отсутствует (demo/не установлен).
