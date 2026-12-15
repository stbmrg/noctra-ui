# Noctra UI

[![Release](https://img.shields.io/github/v/release/stbmrg/noctra-ui?display_name=tag&sort=semver&style=flat-square)](https://github.com/stbmrg/noctra-ui/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-green?style=flat-square)](LICENSE)
[![Go 1.26+](https://img.shields.io/badge/Go-1.26%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](go.mod)
[![Linux amd64/arm64](https://img.shields.io/badge/Linux-amd64%20%7C%20arm64-2ea043?style=flat-square&logo=linux&logoColor=white)](https://github.com/stbmrg/noctra-ui/releases)
[![Release build](https://github.com/stbmrg/noctra-ui/actions/workflows/release.yml/badge.svg)](https://github.com/stbmrg/noctra-ui/actions/workflows/release.yml)
[![Discussions](https://img.shields.io/badge/Discussions-open-6f5cff?style=flat-square&logo=github)](https://github.com/stbmrg/noctra-ui/discussions)

🇷🇺 **Русский** · [🇺🇸 English](README.en.md)

Веб-панель управления прокси-сервером [mieru](https://github.com/enfein/mieru) (`mita`).
Лёгкая альтернатива 3x-ui для одного протокола: пользователи, квоты, трафик, транспорты TCP/UDP,
подписки и конфигурации, совместимые с Hiddify и Clash.

> **Noctra UI 1.2.0 — стабильный релиз.** Раздел WARP (выход трафика mita через Cloudflare WARP), CLI (`status`/`doctor`, `show` с OSC52, управление пользователями, `--dry-run`), откат mita при неудачном обновлении и случайные свободные порты mieru в установщике; поддержка mieru 3.41.0. Бета-сборки следующих изменений публикуются в [noctra-ui-dev/releases/tag/beta](https://github.com/stbmrg/noctra-ui-dev/releases/tag/beta).
>
> Управление mieru, ноды, подписки, Telegram, лимиты IP и Scanner Shield — в одном бинарнике без Xray и лишнего стека.

## Почему Noctra UI

- **Создана под mieru.** Официальный `mita`, TCP/UDP, traffic pattern, порты и диапазоны, обновление mieru — без Xray и лишнего стека.
- **Для сетей с DPI.** TCP и UDP одновременно, client-side port hopping по диапазону, traffic pattern (включая пресет TSPU против обрыва на ~16 КБ), MTU и обязательный user hint (mieru 3.41.0+); Scanner Shield и защита подписки против сканеров и утечек.
- **Один бинарник, минимум эксплуатации.** SQLite, systemd, установка одной командой, SSH-меню, бэкапы и обновления с pre-update backup и автооткатом.
- **Надёжные раскатки.** Managed nodes с отдельными паролями и HTTPS pinning, ревизии, commit-confirm, тестовая нода и автоматический откат.
- **Клиенты и подписки.** Hiddify/sing-box, mihomo/Clash, `mieru://`, QR, несколько серверов с failover и режим «Россия напрямую».
- **Понятный контроль.** TOTP, аудит, Prometheus/Zabbix, диагностика, сессии, Telegram-уведомления и самообслуживание пользователей.

## Возможности

- **Установка одной командой** на Ubuntu 24.04+, Debian 12+, RHEL/Rocky 9+ (amd64/arm64): спрашивает язык, порт панели и создаёт HTTPS-сертификат: доверенный короткоживущий Let’s Encrypt для IP (автопродление через `acme.sh`), Let’s Encrypt для домена или self-signed.
- **Автоматическая установка mieru (mita и клиента mieru)** вместе с панелью; обновление из раздела «Обновления» и автоматическая проверка при входе в панель.
- **Центр обновлений**: короткая версия панели на главной, проверка релизов GitHub, установка панели в один клик с SHA256, стабильные версии mieru с выбором для обновления или отката.
- **Бэкапы**: ручные и автоматические (день/3 дня/неделя/месяц после 04:00), 3 копии, отдельный бэкап перед обновлением, скачивание/загрузка архива и восстановление на новом IP без переноса старых TLS-сертификатов.
- **Управление из SSH**: команда `sudo noctra-ui` открывает меню со статусом, стартом/стопом/перезапуском, **актуальными** параметрами входа, сбросом пароля, полным удалением, переустановкой панели и обновлением панели/mieru с предварительным бэкапом.
- **Пользователи**: создание, редактирование, включение/отключение, удаление, генерация пароля,
  скользящие квоты (дни + ГБ), срок действия, `allowPrivateIP`/`allowLoopbackIP`, заметки, теги,
  массовые операции, импорт/экспорт CSV/JSON, токены подписок.
  Если активных пользователей нет, главная и «Диагностика» показывают подсказку создать первого.
- **Транспорты**: отдельные переключатели TCP и UDP со своими списками портов и защитой от выключения
  обоих транспортов и от включённого транспорта без портов.
- **Безопасность входа**: TOTP/2FA с резервными кодами, доверенные прокси и реальный IP клиента,
  отдельный путь подписок с совместимостью со старыми `/sub/` ссылками.
- **Маршрутизация клиентов**: режим «Россия напрямую» для Clash/mihomo, российские rule-set,
  MIT-зеркало правил и свои списки direct/proxy/block.
- **Трафик**: 1/7/30 дней из `mita get users`, статус квот, график динамики за 30 дней.
- **WARP**: режим выхода — прямой или через Cloudflare WARP (трафик mita выходит через Cloudflare, сайты не видят IP сервера); проверка фактического exit IP.
- **CLI**: `status`/`doctor` (JSON и коды выхода), `show <user>` (link/JSON/mihomo/sing-box + копирование через OSC52), управление пользователями (`user add/del/passwd/quota/list`) с `--dry-run` и единой блокировкой.
- **Конфигурации клиентов**: Hiddify/sing-box JSON, mihomo/Clash Meta YAML, официальные `mieru://`
  (protobuf) и `mierus://` (simple), `client.json`, QR-коды и персональные подписки.
- **Настройки сервера**: порты и диапазоны, адрес прослушивания, MTU, DNS-политика и статические хосты,
  интервал метрик, TCP idle timeout, traffic patterns (включая расширенную фрагментацию mieru 3.41.0); история конфигурации с diff и откатом.
- **Мониторинг**: защищённые токеном Prometheus `/metrics` и JSON `/api/monitoring`, готовый шаблон Zabbix.
- **Дашборд сервера**: CPU и per-core, память и swap, диск и I/O, сеть, TCP/UDP-соединения, uptime,
  нагрузка, процессы, история метрик за час и живое обновление.
- **Обновления**: панель (stable/beta) и mieru (stable), release notes, автоматические проверки, автообновление панели и mita с pre-update backup и автооткатом.
- **Диагностика**: статус mieru/systemd, проверка статуса службы, NTP, BBR, прослушиваемые порты, метрики,
  журнал, аудит, reload/restart/stop/start.
- **Проверки сети**: ping до домена/IP, проверка TCP-порта (аналог telnet) и traceroute прямо из панели.
- **Подключения**: отдельная страница с SOCKS5-прокси, правилами Direct/Block/через каскад и каскадом серверов
  A → B через локальный mieru-коннектор (без публичного SOCKS5 между серверами).
- **SSH-терминал в браузере**: подключение к другому серверу; доступы хранятся в зашифрованном vault браузера.
- **PWA**: установка панели как приложения из Chrome/Edge/Safari (требуется HTTPS).
- **Лимиты IP и Scanner Shield**: защита подписки по уникальным IP, глобальный nftables-лимит, случайные ловушки на установку и баны сканеров.
- **Безопасность**: bcrypt для пароля администратора, шифрованная AES-256-GCM копия для меню управления, сессии с CSRF, rate-limit входа, шифрование паролей клиентов, CSP, аудит действий.
- **RU/EN** интерфейс с локализованным календарём, тёмная/светлая тема, онлайн-статус, закреплённая кнопка сохранения, переключатель BBR, адаптивная вёрстка, без CDN и внешних ресурсов.

## Исходный код и сборка

Проект полностью открыт: исходники панели, шаблоны, статические файлы и установщик лежат в этом
репозитории.

```bash
git clone https://github.com/stbmrg/noctra-ui.git
cd noctra-ui
go build -trimpath -ldflags "-s -w -X github.com/stbmrg/noctra-ui/internal/config.Version=dev" \
  -o build/noctra-ui ./cmd/noctra-ui
go build -trimpath -ldflags "-s -w -X github.com/stbmrg/noctra-ui/internal/config.Version=dev" \
  -o build/noctra-node ./cmd/noctra-node
```

Требуется Go 1.26+. Проверка перед сборкой: `go vet ./... && go test ./...`.

Релизный workflow: [`.github/workflows/release.yml`](.github/workflows/release.yml).

## Скриншоты

<details>
<summary>Показать скриншоты интерфейса</summary>

| | |
|---|---|
| ![Панель](docs/screenshots/dashboard.png) | ![Пользователи](docs/screenshots/users.png) |
| ![Пользователь](docs/screenshots/user-detail.png) | ![Сервер](docs/screenshots/server.png) |
| ![Настройки, английский](docs/screenshots/settings-en.png) | ![Диагностика и проверки](docs/screenshots/diagnostics.png) |
| ![Подключения](docs/screenshots/outbounds.png) | ![SSH-терминал](docs/screenshots/terminal.png) |
| ![Мобильная версия](docs/screenshots/mobile.png) | ![Scanner Shield](docs/screenshots/scanner-shield.png) |

</details>

## Установка одной командой

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh | sudo bash
```

С параметрами (без интерактивных вопросов):

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh \
  | sudo bash -s -- --port 2096
```

Если вы уже root:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh)
```

Установщик скачивает архив релиза из Release Assets этого репозитория, проверяет SHA256, ставит
`/usr/local/bin/noctra-ui`, создаёт `/etc/noctra-ui` (0700), пишет systemd-службу, запускает
панель и печатает сгенерированные данные администратора. В начале установки он спрашивает язык,
порт панели, TCP-порт mieru и UDP-диапазон mieru, затем предлагает доверенный короткоживущий
Let’s Encrypt-сертификат для IP, сертификат для домена или self-signed. Официальный пакет `mita` устанавливается автоматически; панель
автоматически проверяет обновления панели и mieru при входе, а раздел **«Обновления»** показывает
версии и доступные действия.

| Параметр | Описание |
|---|---|
| `--port N` | порт панели (по умолчанию `2096`, спрашивается интерактивно) |
| `--tcp-port N` | TCP-порт mieru (по умолчанию случайный свободный, спрашивается интерактивно; только при первой установке) |
| `--udp-range A-B` | UDP-диапазон mieru (по умолчанию случайный свободный; `none` отключает UDP) |
| `--listen ADDR` | адрес прослушивания (по умолчанию `0.0.0.0`) |
| `--domain DOMAIN`, `--email EMAIL` | сертификат Let’s Encrypt для домена |
| `--ip-cert` | доверенный короткоживущий Let’s Encrypt-сертификат для публичного IP |
| `--self-signed`, `--letsencrypt`, `--no-tls` | режим сертификата (по умолчанию спрашивается) |
| `--lang ru\|en` | язык установщика без интерактивного вопроса |
| `--tls-cert PATH`, `--tls-key PATH` | отдавать панель по HTTPS |
| `--panel-url URL` | публичный базовый URL для ссылок подписок |
| `--no-mita [--mita-version V]` | не устанавливать сервер mieru (`mita`) автоматически |
| `--version V`, `--ref REF` | версия панели / git-ref для загрузки |
| `--binary PATH` | установить локальный бинарник (offline) |
| `--dry-run` | скачать и проверить архив, затем выйти без установки |
| `--no-start`, `--force` | не запускать службу / пропустить проверку ОС |

После установки:

1. Откройте `https://IP_СЕРВЕРА:2096` и войдите с данными, которые напечатал установщик
   (они же лежат в `/etc/noctra-ui/initial_admin.txt`).
2. Смените пароль по запросу панели.
3. Создайте первого пользователя — mieru запустится автоматически.
4. Откройте порты панели и mieru в firewall/security group (`2096/tcp` и порты mieru,
   которые напечатал установщик; по умолчанию он выбирает случайные свободные TCP-порт
   и UDP-диапазон).
5. Создайте пользователей и импортируйте Hiddify-ссылку или URL подписки.
6. Для управления панелью выполните `sudo noctra-ui`; пункт **«Параметры доступа»** покажет URL,
   логин и первичный пароль, если он ещё не менялся.

Подробно: [Установка](docs/ru/installation.md) ·
[Настройка](docs/ru/configuration.md) · [CLI](docs/ru/cli.md) · [Клиенты](docs/ru/clients.md).

## Удаление

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/uninstall.sh | sudo bash
```

Полная очистка, включая данные панели и mita:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/uninstall.sh | sudo bash -s -- --all
```

Без параметров удаляются служба и бинарник; `/etc/noctra-ui` и mita сохраняются.
Полное руководство: [Удаление](docs/ru/uninstall.md).

## Совместимость

| Клиент | mieru | Как подключать |
|---|---|---|
| **Hiddify** (Android/iOS/Windows/macOS/Linux) | да | `/sub/<token>/hiddify` (sing-box JSON с mieru outbound) или Hiddify-ссылка |
| Karing, ClashMi, Clash Verge Rev, Shadowrocket, ClashMetaForAndroid, husi | да | `/sub/<token>/clash` (mihomo YAML) или mieru-ссылки |
| Официальный клиент mieru | да | `mieru://` (protobuf) или `mierus://` (simple) |
| Клиенты без mihomo/mieru | нет | в upstream sing-box mieru отсутствует |

Для Hiddify ≤ 5.5.5 указывайте в настройках панели **IP**, а не домен: эти версии не резолвят
домены внутри mieru-профиля.

## Документация

| Русский | English |
|---|---|
| [Оглавление документации](docs/ru/index.md) | [Documentation index](docs/en/index.md) |
| [Установка](docs/ru/installation.md) | [Installation](docs/en/installation.md) |
| [Удаление](docs/ru/uninstall.md) | [Uninstall](docs/en/uninstall.md) |
| [Сервер и пользователи](docs/ru/configuration.md) | [Server and users](docs/en/configuration.md) |
| [Каскад серверов](docs/ru/cascades.md) | [Server cascade](docs/en/cascades.md) |
| [Управляемые ноды](docs/ru/nodes.md) | [Managed nodes](docs/en/nodes.md) |
| [Массовые операции](docs/ru/users-bulk.md) | [Bulk operations](docs/en/users-bulk.md) |
| [История конфигурации](docs/ru/config-history.md) | [Configuration history](docs/en/config-history.md) |
| [Мониторинг](docs/ru/monitoring.md) | [Monitoring](docs/en/monitoring.md) |
| [Обновления](docs/ru/updates.md) | [Updates](docs/en/updates.md) |
| [Клиенты](docs/ru/clients.md) | [Clients](docs/en/clients.md) |
| [Подписки](docs/ru/subscriptions.md) | [Subscriptions](docs/en/subscriptions.md) |
| [Эксплуатация и безопасность](docs/ru/operations.md) | [Operations and security](docs/en/operations.md) |
| [Резервные копии](docs/ru/backups.md) | [Backups](docs/en/backups.md) |
| [Архитектура](docs/ru/architecture.md) | [Architecture](docs/en/architecture.md) |
| [Россия: блокировки](docs/ru/russia.md) | [Russia: blocking reality](docs/en/russia.md) |
| [Диагностика и FAQ](docs/ru/troubleshooting.md) | [Troubleshooting and FAQ](docs/en/troubleshooting.md) |

## Безопасность кратко

Пароль администратора хранится как bcrypt-хеш. Сессии — HttpOnly/SameSite cookie с CSRF-токеном
на сессию и rate-limit входа. Пароли клиентов должны быть восстановимы для генерации ссылок,
поэтому хранятся зашифрованными AES-256-GCM ключом `/etc/noctra-ui/secret.key` (0600).
Поставьте панель за HTTPS, ограничьте её порт по IP/VPN и делайте бэкап `/etc/noctra-ui` вместе с ключом.

## Обсуждения

Вопросы по установке, настройке и предложения новых функций — в
[GitHub Discussions](https://github.com/stbmrg/noctra-ui/discussions). Баги и воспроизводимые
ошибки лучше оформлять через [Issues](https://github.com/stbmrg/noctra-ui/issues).

## Статус

Текущая стабильная версия — **1.2.0**. Ветка `dev` содержит ту же версию; следующие изменения публикуются в бета-сборках. Первый полноценный релиз — **0.8.0**. Исходный код открыт, релизные архивы собираются в GitHub Actions и
публикуются в Release Assets. Полный список изменений — в [CHANGELOG.md](CHANGELOG.md). Перед установкой можно
проверить исходники и собрать панель самостоятельно.

## Лицензия

MIT. mieru/mita распространяется под GPL-3.0 и устанавливается отдельным пакетом.

