# Mieru Panel

Панель управления прокси-сервером **mieru** (`mita`) — лёгкая альтернатива 3x-ui для одного протокола.
Один статический бинарник, встроенный веб-интерфейс (RU/EN), SQLite, автогенерация учётных данных,
управление пользователями, квотами, портами и трафиком.

> Панель не является форком 3x-ui и не использует Xray. Она управляет официальным демоном `mita`
> через его CLI и хранит собственные метаданные (пароли пользователей, токены подписок) в SQLite.

## Скриншоты

| | |
|---|---|
| ![Панель](docs/screenshots/dashboard.png) | ![Пользователь](docs/screenshots/user-detail.png) |
| ![Сервер](docs/screenshots/server.png) | ![Настройки, английский](docs/screenshots/settings-en.png) |
| ![Пользователи](docs/screenshots/users.png) | ![Мобильная версия](docs/screenshots/mobile.png) |

## Возможности

- **Установка mita в один клик** из раздела «Диагностика»: скачивание официального `.deb`/`.rpm`,
  `dpkg`/`rpm`, `systemctl enable --now mita`, потоковый лог установки.
- **Пользователи**: создание, редактирование, включение/отключение, удаление, автогенерация пароля,
  квоты mita (дни + ГБ, скользящее окно), срок действия, `allowPrivateIP`/`allowLoopbackIP`, заметки.
- **Трафик**: 1/7/30 дней из `mita get users`, статус квот из `mita get quotas`, история для графиков.
- **Подключение**: `mieru://` (стандартная), `mierus://` (simple), `client.json`, mihomo/Clash YAML,
  sing-box JSON для Hiddify, QR-код, персональная подписка `/sub/<token>`.
- **Сервер**: порты TCP/UDP и диапазоны, `listenIPAddress`, MTU, DNS-политика и статические хосты,
  `advancedSettings` (user hint, метрики, TCP idle), traffic pattern с пресетами, egress (SOCKS5 + правила).
  Транспорты TCP и UDP включаются/отключаются отдельными переключателями; панель не даст оставить
  оба выключенными и требует хотя бы один порт у включённого транспорта.
- **Диагностика**: статус mita, systemd, NTP, BBR, прослушиваемые порты, метрики, журнал, аудит,
  перезапуск/reload/stop/start, проверка обновлений.
- **Безопасность**: bcrypt, сессии с CSRF, rate-limit входа, шифрование паролей пользователей AES-256-GCM,
  CSP, аудит действий, смена пароля при первом входе.
- **RU/EN**, тёмная/светлая тема, адаптивная вёрстка, без CDN и внешних зависимостей.

## Совместимость

| Клиент | mieru | Как подключать |
|---|---|---|
| **Hiddify** (Android/iOS/Windows/macOS/Linux) | да | подписка `/sub/<token>/hiddify` (sing-box JSON, `type: mieru`) или ссылка «Hiddify» |
| Karing, ClashMi, Clash Verge Rev, Shadowrocket, ClashMetaForAndroid, husi | да | подписка `/sub/<token>/clash` (mihomo YAML) или ссылка mieru |
| Официальный клиент mieru | да | `mieru://` (стандартная) или `mierus://` (simple) |
| NekoBox / sing-box без mihomo | нет | mieru отсутствует в upstream sing-box |

Особенности, учтённые в панели:

- Hiddify Manager отдаёт mieru как `mieru://user:pass@host/?handshake-mode=...&port=...&protocol=TCP`
  и как sing-box outbound `"type":"mieru"` с `portBindings`. Панель генерирует ровно эти форматы.
- Для Hiddify ≤ 5.5.5 в конфиг подставляется **IP**, а не домен: старые версии не резолвят имя.
- Hiddify Manager по умолчанию использует `HANDSHAKE_NO_WAIT`, `MULTIPLEXING_HIGH`, MTU 1400 —
  те же значения панель предлагает по умолчанию.
- Официальный `mieru://` — это base64 protobuf, а не simple-формат. Панель кодирует protobuf корректно
  (проверено `mieru explain config` v3.40.0).

## Быстрый старт (Ubuntu 24.04+)

```bash
# 1. Соберите бинарник под Linux (на машине с Go 1.24+)
make build-linux

# 2. Скопируйте на сервер
scp build/mieru-panel-linux-amd64 root@SERVER:/root/
scp install.sh root@SERVER:/root/

# 3. Установите
ssh root@SERVER
chmod +x install.sh
./install.sh --binary /root/mieru-panel-linux-amd64 --port 2096
```

Установщик поддерживает Ubuntu 24.04+, Debian 12+, RHEL/Rocky/Alma 9+ (amd64/arm64), создаёт
systemd-службу, каталог `/etc/mieru-panel` (0700) и печатает данные первого входа.

> **Важно:** если на этом же сервере уже работает Hiddify Manager с включённым mieru, сначала
> отключите mieru в Hiddify (или задайте панели другие порты). Иначе два демона будут конфликтовать
> за порт 42242. Панель управляет собственным `mita`, а не mieru внутри Hiddify.

Если релиз опубликован на GitHub, бинарник можно не копировать:

```bash
./install.sh --port 2096
```

### Первый вход

Логин и пароль генерируются при первом запуске и выводятся в консоль, а также сохраняются в
`/etc/mieru-panel/initial_admin.txt` (0600). После входа панель требует сменить пароль.

### Установка mita

Откройте **Диагностика → Установить mita**. Панель скачает официальный пакет с GitHub, установит его и
включит службу `mita`. После установки нажмите **Сохранить и применить** на странице «Сервер»,
чтобы записать конфигурацию и запустить прокси.

### Порты и firewall

По умолчанию панель предлагает `42242/TCP` и диапазон `20200-20210/UDP`. Откройте их снаружи:

```bash
ufw allow 2096/tcp          # панель (лучше ограничить по IP)
ufw allow 42242/tcp         # mieru TCP
ufw allow 20200:20210/udp   # mieru UDP
```

В облаке (Exoscale, Hetzner и т.п.) те же порты нужно открыть в Security Group. Панель **не меняет
firewall автоматически** — это осознанно, чтобы не отрезать себе SSH.

## Пользователи и ссылки

На странице пользователя доступны:

- **Hiddify-ссылка** `mieru://...` — вставить в Hiddify «Добавить профиль → из буфера».
- **Подписка** `https://panel.example.com/sub/<token>` — Hiddify сам выберет формат по URL:
  - `/sub/<token>/hiddify` — sing-box JSON;
  - `/sub/<token>/clash` — mihomo YAML;
  - `/sub/<token>/json` — `client.json` для официального клиента;
  - `/sub/<token>/links` — две ссылки (`mieru://` Hiddify + `mierus://`).
- **QR-код** для быстрого импорта с телефона.
- Токен подписки можно перевыпустить (старая ссылка перестанет работать).

Заголовок `Subscription-Userinfo` отдаёт клиенту использованный трафик, лимит квоты и дату окончания.

## Безопасность

- Пароль администратора — bcrypt (cost 12), сессия 12 часов, HttpOnly/SameSite=Lax, Secure при HTTPS.
- CSRF-токен на каждую сессию, проверка для всех POST.
- Rate-limit: 10 попыток входа с одного IP за 15 минут.
- Пароли пользователей mieru должны быть восстановимы для генерации ссылок, поэтому хранятся в SQLite
  в зашифрованном виде (AES-256-GCM). Ключ — `/etc/mieru-panel/secret.key` (0600).
- CSP запрещает внешние скрипты, X-Frame-Options: DENY, Referrer-Policy: no-referrer.
- Аудит: вход, смена пароля, действия с пользователями, изменение конфигурации, установка mita.

Рекомендуется поставить панель за HTTPS (собственный сертификат или reverse proxy), ограничить доступ
по IP/VPN и делать бэкап `/etc/mieru-panel` (БД + ключ): без ключа пароли пользователей не восстановить.

## Архитектура

```
Браузер → mieru-panel (Go, HTTP/HTTPS)
             ├─ SQLite /etc/mieru-panel/panel.db   (пользователи, настройки, аудит)
             ├─ AES-ключ /etc/mieru-panel/secret.key
             └─ mita CLI (/usr/bin/mita) → mita daemon → порты mieru
```

- Панель — единственный источник истины для пользователей. При любом изменении она собирает полный
  `server.json`, вызывает `mita replace config`, затем `mita reload` (если менялись только пользователи)
  или `mita stop && mita start` (если менялись порты/MTU/DNS/traffic pattern).
- `mita describe config` используется для показа действующей конфигурации и сравнения.
- Трафик читается из `mita get users` / `get quotas` и складывается в историю раз в 5 минут.
- Истёкшие пользователи автоматически отключаются фоновой задачей и исключаются из конфига.

Подробности — в [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) и [`docs/HIDDIFY.md`](docs/HIDDIFY.md).

## Обслуживание

```bash
systemctl status mieru-panel
journalctl -u mieru-panel -f
systemctl restart mieru-panel

# бэкап
tar czf mieru-panel-backup.tgz /etc/mieru-panel

# обновление
systemctl stop mieru-panel
install -m 0755 mieru-panel-linux-amd64 /usr/local/bin/mieru-panel
systemctl start mieru-panel

# удаление (данные сохраняются)
./uninstall.sh
# удаление с данными и mita
./uninstall.sh --purge --remove-mita
```

## Рекомендации для РФ (декабрь 2026)

- Держите **TCP и UDP**: в части AS ТСПУ «замораживает» TCP после ~8–25 пакетов, UDP продолжает работать.
- Несколько портов и диапазон повышают устойчивость: клиент выбирает случайный порт.
- **Вход и выход должны быть на разных IP** (WARP или второй сервер): российские приложения определяют
  VPN по выходному адресу и способствуют блокировке IP.
- MTU 1400, `userHintIsMandatory=true`, BBR и NTP (расхождение часов ≤ 4 минут) — базовые требования mieru.
- Traffic pattern: «лёгкий» почти не влияет на скорость, «сильный» (low entropy) заметно медленнее,
  включайте при активном DPI.
- Домены в конфигах Hiddify ≤ 5.5.5 не работают — указывайте IP.

## Ограничения

- Панель управляет одним сервером `mita` (multi-node не входит в MVP).
- Нет биллинга, Telegram-бота и платёжных интеграций.
- Traffic pattern задаётся на сервере; в клиентские ссылки он не включается.
- `mita` хранит только хеши паролей, поэтому восстановление пароля пользователя возможно только из БД панели.
- Hiddify-совместимость проверена по формату Hiddify Manager 14.x; для старых версий используйте IP.

## Разработка

```bash
go build ./...
go test ./...
go vet ./...

# локальный UI без mita
go run ./cmd/mieru-panel --demo --addr 127.0.0.1:2096 --data-dir ./data
```

Demo-режим подменяет `mita` заглушкой и не трогает систему.

## English (short)

Mieru Panel is a lightweight web UI for the **mieru** proxy (`mita`), built as a single static Go binary
with an embedded RU/EN interface and SQLite storage. It installs and updates mita, manages users, quotas,
expiry, ports (TCP/UDP), MTU, DNS, advanced settings and traffic patterns, shows traffic and diagnostics,
and generates:

- `mieru://` (standard, protobuf) and `mierus://` (simple) links;
- mihomo/Clash Meta YAML (`type: mieru`) for Karing, ClashMi, Clash Verge Rev, Shadowrocket;
- sing-box JSON with a mieru outbound for **Hiddify** (`/sub/<token>/hiddify`);
- `client.json` for the official mieru client;
- QR codes and per-user subscription URLs.

Install on Ubuntu 24.04+ with `./install.sh`, sign in with the generated credentials, install mita from
Diagnostics, open TCP/UDP ports, and create users. Passwords are encrypted at rest; the admin password is
bcrypt-hashed; sessions use CSRF tokens and rate limiting.

## Лицензия

MIT. mieru/mita распространяются под GPL-3.0 и устанавливаются как отдельные пакеты.

