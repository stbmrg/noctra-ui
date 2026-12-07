# Noctra UI

[![Release](https://img.shields.io/github/v/release/stbmrg/noctra-ui?display_name=tag&sort=semver&style=flat-square)](https://github.com/stbmrg/noctra-ui/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-green?style=flat-square)](LICENSE)
[![Go 1.24+](https://img.shields.io/badge/Go-1.24%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](go.mod)
[![Linux amd64/arm64](https://img.shields.io/badge/Linux-amd64%20%7C%20arm64-2ea043?style=flat-square&logo=linux&logoColor=white)](https://github.com/stbmrg/noctra-ui/releases)
[![Release build](https://github.com/stbmrg/noctra-ui/actions/workflows/release.yml/badge.svg)](https://github.com/stbmrg/noctra-ui/actions/workflows/release.yml)
[![Discussions](https://img.shields.io/badge/Discussions-open-6f5cff?style=flat-square&logo=github)](https://github.com/stbmrg/noctra-ui/discussions)

🇷🇺 **Русский** · [🇺🇸 English](README.en.md)

Веб-панель управления прокси-сервером [mieru](https://github.com/enfein/mieru) (`mita`).
Лёгкая альтернатива 3x-ui для одного протокола: пользователи, квоты, трафик, транспорты TCP/UDP,
подписки и конфигурации, совместимые с Hiddify и Clash.

> **Ветка `dev` — бета 0.11.0.** Здесь новые функции до стабильного релиза; стабильная версия — 0.8.5 в [stbmrg/noctra-ui](https://github.com/stbmrg/noctra-ui). Бета-сборки публикуются в [releases/tag/beta](https://github.com/stbmrg/noctra-ui-dev/releases/tag/beta).
>
> **0.11.0 — админ-команды в Telegram:** `/status`, `/nodes`, `/diag`, `/sync`, `/backup`, `/update` и `/revoke` по allowlist личных чатов, с подтверждениями и аудитом. Плюс всё из 0.10.x: уведомления, `/start`, метрики нод и аудит интерфейса.
> Панель не использует Xray и не является форком 3x-ui. Она управляет официальным демоном `mita`
> через его CLI и хранит собственные метаданные (пользователи, токены, аудит) в SQLite.

> **0.9.2 — одноразовый код подключения ноды.** Ноду можно подключить вручную по токену
> или одним кодом из панели: агент сам зарегистрируется и получит постоянный токен.
> На ноду отправляются только выбранные пользователи; мёртвые ноды исключаются из подписок.
> Порты, MTU и traffic pattern синхронизируются через `noctra-node`, без SSH.
> Первый полноценный релиз — **0.8.0**.

## Почему Noctra UI

- **Заточен под mieru, а не Xray.** Управляет официальным `mita`, поддерживает TCP/UDP,
  traffic patterns, несколько портов и обновление mieru из панели.
- **Для сетей с блокировками и DPI.** TCP и UDP можно держать включёнными одновременно,
  а `traffic pattern`, MTU и user hint помогают переживать заморозку TCP и активное
  зондирование. Практические заметки — в разделе [Россия: блокировки](docs/ru/russia.md).
- **Вход и выход можно разделить.** Каскад A → B поднимает локальный mieru-коннектор и
  позволяет направить на выходной сервер весь трафик, выбранные сайты или отдельные правила.
- **Telegram-бот.** Уведомления администратору (обновления, ошибки бэкапа, статусы нод, авто-откат)
  и самообслуживание пользователей: `/start <код>` присылает ссылки, трафик и срок действия.
  Токен хранится зашифрованным, бот по умолчанию выключен.
- **Готовые подписки для клиентов.** Hiddify/sing-box JSON, mihomo/Clash Meta YAML,
  `mieru://`, `mierus://`, QR-коды и персональные URL подписок.
- **Несколько серверов в одной подписке.** Добавьте резервные серверы, и Clash/mihomo
  будет автоматически переключаться через `AUTO`/`fallback`, а Hiddify получит несколько
  outbounds и `urltest`. Это клиентский failover; управляемые ноды с синхронизацией — в разделе
  [«Ноды»](docs/ru/nodes.md).
- **Управляемые ноды.** Агент `noctra-node` синхронизирует выбранных пользователей, порты,
  MTU и traffic pattern, отдаёт статус и не получает данные других нод. Подключение — вручную
  по токену или по одноразовому коду из панели. Связь — HTTPS + SHA256 pinning, без SSH.
  Мёртвые ноды автоматически исключаются из новых подписок.
- **Один бинарник и понятная эксплуатация.** SQLite, systemd, SSH-меню `sudo noctra-ui`,
  резервные копии, диагностика, обновления и откат без отдельного стека.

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
- **Конфигурации клиентов**: Hiddify/sing-box JSON, mihomo/Clash Meta YAML, официальные `mieru://`
  (protobuf) и `mierus://` (simple), `client.json`, QR-коды и персональные подписки.
- **Настройки сервера**: порты и диапазоны, адрес прослушивания, MTU, DNS-политика и статические хосты,
  `userHintIsMandatory`, интервал метрик, TCP idle timeout, traffic patterns; история конфигурации с diff и откатом.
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

Требуется Go 1.24+. Проверка перед сборкой: `go vet ./... && go test ./...`.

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
| ![Мобильная версия](docs/screenshots/mobile.png) | |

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
панель и печатает сгенерированные данные администратора. В начале установки он спрашивает язык
(русский/English) и предлагает доверенный короткоживущий Let’s Encrypt-сертификат для IP,
сертификат для домена или self-signed. Официальный пакет `mita` устанавливается автоматически; панель
автоматически проверяет обновления панели и mieru при входе, а раздел **«Обновления»** показывает
версии и доступные действия.

| Параметр | Описание |
|---|---|
| `--port N` | порт панели (по умолчанию `2096`, спрашивается интерактивно) |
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
4. Откройте порты панели и mieru в firewall/security group (`2096/tcp`, `42242/tcp`,
   `20200-20210/udp` по умолчанию).
5. Создайте пользователей и импортируйте Hiddify-ссылку или URL подписки.
6. Для управления панелью выполните `sudo noctra-ui`; пункт **«Параметры доступа»** покажет URL,
   логин и первичный пароль, если он ещё не менялся.

Подробно: [Установка](docs/ru/installation.md) ·
[Настройка](docs/ru/configuration.md) · [Клиенты](docs/ru/clients.md).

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

Текущая версия в разработке — **0.9.2**; последний стабильный релиз — **0.8.5**. Первый полноценный релиз — **0.8.0**. Активная разработка. Исходный код открыт, релизные архивы собираются в GitHub Actions и
публикуются в Release Assets. Полный список изменений — в [CHANGELOG.md](CHANGELOG.md). Перед установкой можно
проверить исходники и собрать панель самостоятельно.

## Лицензия

MIT. mieru/mita распространяется под GPL-3.0 и устанавливается отдельным пакетом.

