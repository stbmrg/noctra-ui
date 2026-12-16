# История изменений / Changelog

## 1.2.0 — CLI, откат mita и случайные порты

### Русский

- **Раздел «WARP».** Пункт меню и страница выхода переименованы в «WARP» (раньше — «Выход» / «Выходной IP»).
- **`noctra-ui status` / `doctor`.** Проверка базы, службы панели, TLS, mita (версия, служба, состояние прокси), пользователей и выхода (режим, WARP-интерфейс, фактический exit IP). `--json` для машинного вывода; коды выхода: `0` — ok, `1` — предупреждения, `2` — ошибки, `3` — ошибка аргументов.
- **`noctra-ui show <user>`.** Форматы `link` (`mierus://`), `hiddify`, `links`, `json` (`client.json`), `mihomo`/`clash`, `singbox`; `--copy`/`--osc52` копирует результат в буфер обмена терминала через OSC52; `--host` переопределяет адрес.
- **CLI-команды пользователей:** `noctra-ui user list|add|del|passwd|quota|show`. Пароли шифруются тем же ключом, изменения пишутся в аудит и применяются к mita (перезапуск или reload, как в панели). `--dry-run` у всех изменяющих команд; неблокирующая single-instance блокировка `/etc/noctra-ui/operation.lock` (её же берёт интерактивное меню).
- **Откат mita при неудачном обновлении.** После установки пакета панель ждёт запуска службы, проверяет версию и ответ `mita status`; при ошибке автоматически возвращает предыдущую версию и проверяет её.
- **Исправлено моргание панели после обновления mieru.** Страница «Обновления» больше не перезагружается бесконечно после завершения задания: готовое задание (`done`) не рендерится повторно по `?job=`, а браузер после завершения переходит на URL без `job`.
- **Случайные свободные порты mieru в установщике.** По умолчанию `install.sh` выбирает случайные свободный TCP-порт и UDP-диапазон (фиксированные `42242/tcp` и `20200-20210/udp` были известным отпечатком); `--tcp-port`, `--udp-range` и переменные `NOCTRA_TCP_PORT`, `NOCTRA_UDP_RANGE` по-прежнему работают.
- Документация: `docs/ru/cli.md`, `docs/en/cli.md`; обновлены установка, обновления и конфигурация.

### English

- **WARP section.** The menu item and exit page are renamed to “WARP” (previously “Exit” / “Exit IP”).
- **`noctra-ui status` / `doctor`.** Checks the database, panel service, TLS, mita (version, service, proxy state), users and the exit (mode, WARP interface, real exit IP). `--json` for machine-readable output; exit codes: `0` — ok, `1` — warnings, `2` — failures, `3` — usage error.
- **`noctra-ui show <user>`.** Formats `link` (`mierus://`), `hiddify`, `links`, `json` (`client.json`), `mihomo`/`clash`, `singbox`; `--copy`/`--osc52` copies the output to the terminal clipboard via OSC52; `--host` overrides the address.
- **User CLI commands:** `noctra-ui user list|add|del|passwd|quota|show`. Passwords are encrypted with the same key, changes are audited and applied to mita (restart or reload as in the panel). `--dry-run` on every mutating command; a non-blocking single-instance lock at `/etc/noctra-ui/operation.lock` (the interactive menu uses it too).
- **mita rollback on failed updates.** After installing the package the panel waits for the service, checks the version and the `mita status` reply; on failure it automatically reinstalls and verifies the previous version.
- **Fixed panel blinking after a mieru update.** The Updates page no longer reloads endlessly after a job finishes: a completed (`done`) job is not rendered again from `?job=`, and the browser navigates to a URL without the job id.
- **Random free mieru ports in the installer.** By default `install.sh` picks a random free TCP port and UDP range (fixed `42242/tcp` and `20200-20210/udp` were a well-known fingerprint); `--tcp-port`, `--udp-range` and `NOCTRA_TCP_PORT`, `NOCTRA_UDP_RANGE` still work.
- Docs: `docs/ru/cli.md`, `docs/en/cli.md`; installation, updates and configuration pages updated.

## 1.1.0 — выход через Cloudflare WARP

### Русский

- **Новый раздел «WARP».** Режим определяет, какой IP-адрес видят сайты для трафика mita:
  - **Напрямую** — IP сервера, как раньше;
  - **Cloudflare WARP** — панель регистрирует устройство WARP через API Cloudflare, создаёт
    WireGuard-интерфейс `noctra-warp` через systemd-networkd и направляет в таблицу 51820 только
    трафик пользователя `mita` (policy rule `uidrange`). Панель, SSH, обновления и остальные
    службы остаются на прямом маршруте сервера.
- **Проверка exit IP.** Страница показывает IP, который видят сайты (запрос к `cdn-cgi/trace`
  от имени `mita`), прямой IP сервера и статус `warp=on/off`.
- **Кнопки сохранения по всей панели.** «Сохранить»/«Применить» в формах настроек (сервер,
  выходной IP, настройки, бэкапы, ноды, подключения, обновления) подсвечиваются только при
  наличии несохранённых изменений; без изменений кнопка приглушена и неактивна.
- **Безопасное переключение.** Перед включением панель проверяет `warp=on`; при неудаче конфиги
  удаляются, правила откатываются, режим остаётся прямым. При выключении удаляются файлы
  `90-noctra-warp.*`, правило и таблица. Файлы создаются с правами `root:systemd-network 0640`,
  приватный ключ недоступен другим пользователям. Если DNS идёт через systemd-resolved
  (127.0.0.53), панель предупреждает, что DNS-запросы mita не попадают в WARP.
- **Требования:** systemd-networkd, модуль WireGuard, `setpriv` (util-linux), пользователь `mita`.
- Документация: `docs/ru/exit.md`, `docs/en/exit.md`.

### English

- **New WARP section.** The mode selects which IP address websites see for mita traffic:
  - **Direct** — the server IP, as before;
  - **Cloudflare WARP** — the panel registers a WARP device via the Cloudflare API, creates the
    `noctra-warp` WireGuard interface through systemd-networkd and routes only the `mita` user's
    traffic into table 51820 (uidrange policy rule). The panel, SSH, updates and other services
    stay on the server's direct route.
- **Exit IP check.** The page shows the IP websites see (`cdn-cgi/trace` as `mita`), the direct
  server IP and the `warp=on/off` status.
- **Save buttons across the panel.** “Save”/“Apply” buttons in settings forms (server, exit IP,
  settings, backups, nodes, connections, updates) are highlighted only when there are unsaved
  changes; otherwise the button stays muted and disabled.
- **Safe switching.** Before enabling, the panel verifies `warp=on`; on failure configs are removed
  and changes rolled back, keeping direct mode. Disabling removes the `90-noctra-warp.*` files,
  the rule and the table. Files are created as `root:systemd-network 0640` so the private key is
  not readable by other users. If DNS goes through systemd-resolved (127.0.0.53), the panel warns
  that mita's DNS queries do not reach WARP.
- **Requirements:** systemd-networkd, the WireGuard module, `setpriv` (util-linux), the `mita` user.
- Docs: `docs/ru/exit.md`, `docs/en/exit.md`.

## 1.0.4 — mieru 3.41.0: расширенная TCP-фрагментация и обязательный user hint

### Русский

- **Поддержка mieru 3.41.0.** Новые поля `tcpFragment`: `target` (`SESSION` / `FIRST_WRITE`),
  `minLen` / `maxLen` (0–1024), `maxFragments` (0 или 2–16). `FIRST_WRITE` ограничивает только
  первый TCP-сегмент соединения — рекомендованный mieru приём против эвристик вроде обрыва
  на ~16 КБ. Поля доступны в тонкой настройке на страницах «Сервер» и в форме ноды.
- **Пресет TSPU (16 КБ)** теперь включает `FIRST_WRITE`, 8–16 байт и 2 фрагмента (действует
  на mita 3.41.0+).
- **Клиентский traffic pattern** (Clash/mihomo, `mieru://`, `client.json`) кодирует новые поля;
  старые клиенты их игнорируют.
- **User hint стал обязательным в mieru 3.41.0.** Тумблер «Требовать подсказку пользователя»
  убран из интерфейса, панель всегда отправляет `userHintIsMandatory: true` (для старых mita
  это безопасно). Клиенты **mieru ≤ 3.30.1** и **mihomo ≤ 1.19.23** к серверу 3.41.0 не
  подключатся — предупреждение добавлено в окно обновления mieru и в документацию.
- **Совместимость со старыми mita.** На серверах и нодах с mita < 3.41.0 новые поля фрагментации
  не отправляются, чтобы `mita apply config` не падал на неизвестных полях.

### English

- **mieru 3.41.0 support.** New `tcpFragment` fields: `target` (`SESSION` / `FIRST_WRITE`),
  `minLen` / `maxLen` (0–1024), `maxFragments` (0 or 2–16). `FIRST_WRITE` caps only the first
  TCP segment of a connection — the mieru recommendation against heuristics such as the ~16 KB
  cutoff. The fields are available in fine-tuning on the Server page and in the node form.
- **TSPU (16 KB) preset** now enables `FIRST_WRITE`, 8–16 bytes and 2 fragments (effective on
  mita 3.41.0+).
- **Client traffic pattern** (Clash/mihomo, `mieru://`, `client.json`) encodes the new fields;
  older clients ignore them.
- **User hint is mandatory in mieru 3.41.0.** The “Require user hint” toggle was removed from
  the UI; the panel always sends `userHintIsMandatory: true` (safe for older mita). Clients
  **mieru ≤ 3.30.1** and **mihomo ≤ 1.19.23** will not connect to a 3.41.0 server — a warning
  was added to the mieru update dialog and to the documentation.
- **Older mita compatibility.** On servers and nodes with mita < 3.41.0 the new fragmentation
  fields are not sent, so `mita apply config` does not fail on unknown fields.

## 1.0.3 — вкладки настроек / settings tabs

### Русский

- **«Настройки» разбиты на шесть вкладок:** Основное, Сеть, TLS и безопасность,
  Уведомления, Защита, Журнал. Страница больше не требует прокручивать все настройки подряд.
- Вкладки не переносятся на вторую строку: при нехватке ширины появляется горизонтальная
  прокрутка, активная вкладка автоматически подводится в видимую область. Строка вкладок
  закреплена под верхним меню.
- Активная вкладка сохраняется в `?tab=...`, поэтому работают прямые ссылки, обновление страницы
  и возврат после сохранения формы. В рамках одной сессии вкладка запоминается и при переходах
  без параметра.
- У вкладок есть индикаторы: предупреждение TLS, включённый Telegram, активная защита и точка
  несохранённых изменений.
- Формы разных вкладок сохраняются независимо: сохранение «Основного» больше не перезаписывает
  поля «Сети» скрытыми значениями.
- Без JavaScript все панели показываются подряд, как раньше — вкладки остаются рабочими ссылками.

### English

- **Settings are split into six tabs:** General, Network, TLS and security, Notifications,
  Protection, Audit. The page no longer requires scrolling through every setting at once.
- Tabs never wrap to a second row: when the width is insufficient they scroll horizontally and the
  active tab is brought into view. The tab strip is sticky below the top bar.
- The active tab is kept in `?tab=...`, so direct links, reloads and post-save redirects work. Within
  a browser tab the last active tab is remembered even when the URL has no tab parameter.
- Tabs show indicators for TLS warnings, enabled Telegram, active protection and unsaved changes.
- Forms on different tabs save independently: saving General no longer overwrites Network fields
  with stale hidden values.
- Without JavaScript every panel is shown stacked as before, with the tabs still working as links.

## 1.0.2 — установщик, CLI и PWA / installer, CLI and PWA

### Русский

- **Установщик спрашивает порты mieru.** Кроме порта панели теперь запрашиваются TCP-порт
  (`--tcp-port`, по умолчанию 42242) и UDP-диапазон (`--udp-range`, по умолчанию 20200-20210;
  `none` отключает UDP). Значения валидируются, попадают в первый `server_config` mita, в
  systemd-окружение и в подсказки firewall.
- **CLI стал цветным.** Интерактивное меню `sudo noctra-ui` использует аккуратные ANSI-акценты;
  цвета автоматически отключаются при перенаправлении вывода и с `NO_COLOR`. В «Параметрах
  доступа» показывается, что сертификат самоподписанный и PWA с ним не установится.
- **Карточка диска:** бейдж «Свободно» заменён на «Использовано» — теперь он соответствует
  проценту занятого места, а свободный объём по-прежнему указан в деталях.
- **TLS-сертификат в настройках:** можно указать пути к сертификату и ключу (например, от nginx,
  certbot или 3x-ui). Панель проверяет пару, показывает издателя/SAN/срок и перезапускается для
  применения. В форме есть подсказки с типовыми путями и предупреждение о self-signed/PWA.
- **PWA и TLS:** установщик громко предупреждает, что self-signed не подходит для PWA, проверяет
  занятость порта 80 перед HTTP-01, пробует TLS-ALPN-01 на 443 и переиспользует уже существующий
  Let’s Encrypt-сертификат домена (например, от nginx). В диалоге PWA появляется объяснение, если
  service worker не зарегистрирован из-за недоверенного сертификата.

### English

- **The installer now asks for mieru ports.** Besides the panel port it prompts for the TCP port
  (`--tcp-port`, default 42242) and UDP range (`--udp-range`, default 20200-20210; `none` disables
  UDP). Values are validated and applied to the initial mita `server_config`, the systemd
  environment and firewall hints.
- **Colored CLI.** The `sudo noctra-ui` menu uses subtle ANSI accents and disables colors when
  output is redirected or `NO_COLOR` is set. Access details now flag a self-signed certificate and
  explain that PWA will not install with it.
- **Disk card:** the badge now reads “Used” instead of “Free”, matching the used-percent value;
  free space remains in the details line.
- **TLS certificate in Settings:** enter certificate and key paths (for example from nginx, certbot
  or 3x-ui). The panel validates the pair, shows issuer/SAN/expiry and restarts to apply it. The form
  includes common path hints and a self-signed/PWA warning.
- **PWA and TLS:** the installer clearly warns that self-signed certificates block PWA, pre-checks
  whether port 80 is busy before HTTP-01, falls back to TLS-ALPN-01 on 443 and reuses an existing
  Let’s Encrypt domain certificate (for example, one managed by nginx). The PWA dialog explains when
  the service worker is blocked by an untrusted certificate.

## 1.0.1 — TSPU/16 КБ и клиентский traffic pattern

### Русский

- **Traffic pattern теперь передаётся клиентам.** Clash/mihomo и официальный mieru получают
  `traffic-pattern` из подписки, поэтому клиентский исходящий трафик тоже фрагментируется и
  использует low entropy. `client.json` официального mieru получает объект `trafficPattern`
  (это же используется AWG Manager на Keenetic). Hiddify/sing-box pattern не поддерживает —
  для них работает серверная обработка направления «сервер → клиент».
- **Пресет TSPU (16 КБ)** на странице «Сервер»: low entropy 56, TCP-фрагментация 20 мс,
  printable nonce, без padding. Если обрыв остаётся — low entropy 40/32 и UDP.
- **Выбор транспорта в подписке:** `?transport=udp` или `?transport=tcp` оставляет только порты
  выбранного протокола; если транспорт не настроен, возвращается 400. Параметр сохраняется
  при редиректе по User-Agent.
- Документация: раздел про обрыв на ~16 КБ, матрица проверки (TCP/UDP, pattern, mux, AS),
  инструкция для AWG Manager на Keenetic (URL-подписки, `client.json`, auto-refresh).

### English

- **The traffic pattern is now delivered to clients.** Clash/mihomo and the official mieru client
  receive `traffic-pattern` from the subscription, so client-to-server traffic is fragmented and
  low-entropy as well. The official `client.json` now carries the `trafficPattern` object (also
  used by AWG Manager on Keenetic). Hiddify/sing-box does not support patterns; for them the
  server-side server → client shaping still applies.
- **TSPU (16 KB) preset** on the Server page: low entropy 56, 20 ms TCP fragmentation, printable
  nonce, no padding. If the cutoff persists, use low entropy 40/32 and UDP.
- **Transport selection in subscriptions:** `?transport=udp` or `?transport=tcp` keeps only the
  selected protocol ports; a missing transport returns 400. The parameter survives the
  User-Agent redirect.
- Docs: a section about the ~16 KB cutoff, a test matrix (TCP/UDP, pattern, mux, AS) and an
  AWG Manager on Keenetic guide (URL subscriptions, `client.json`, auto-refresh).

## 1.0.0 — первый стабильный релиз / first stable release

### Русский

Первый стабильный релиз после 0.8.5: собраны все возможности ветки 0.9–0.13 и проведён полный
аудит проекта.

- **Надёжность нод:** ревизии конфигурации, commit-confirm с автоматическим откатом,
  canary/тестовая нода при раскатке, диагностический паспорт, повторная доставка и защита от
  рассинхронизации.
- **Интерфейс:** полная локализация RU/EN, глоссарий, единые числовые степперы, CSP-safe JS
  (без inline-скриптов), аккуратные сетки и карточки, понятные подсказки.
- **Telegram:** уведомления о нодах, бэкапах, обновлениях и лимитах; самообслуживание
  `/start <код>`; админ-команды `/status`, `/nodes`, `/diag`, `/sync`, `/backup`, `/update`,
  `/revoke` с allowlist и подтверждениями.
- **Безопасность:** CSP, CSRF для выхода, защита CSV от формул, pruning служебных таблиц,
  TOTP/2FA, trusted proxies, аудит.
- **Лимиты IP:** защита подписки по уникальным IP (хэши, уведомления/приостановка,
  автовозврат) и глобальный nftables-лимит с подтверждением.
- **Scanner Shield:** случайные ловушки 15–30 портов на установку, детект через nftables,
  баны только на портах mieru/ловушек, авто-отключение при конфликте.
- **Документация и релиз:** обновлены README, документация, скриншоты, проверены ссылки,
  установщик и CLI; миграции совместимы с 0.8.x–0.13.x, перед обновлением рекомендуется бэкап.

### English

The first stable release after 0.8.5: everything from the 0.9–0.13 branch plus a full project
audit.

- **Node reliability:** config revisions, commit-confirm with automatic rollback, canary/test
  node during rollouts, a diagnostic passport, retries and drift protection.
- **Interface:** complete RU/EN localisation, glossary, unified number steppers, CSP-safe JS
  (no inline scripts), tidy grids and cards, clearer hints.
- **Telegram:** notifications for nodes, backups, updates and limits; `/start <code>`
  self-service; admin commands `/status`, `/nodes`, `/diag`, `/sync`, `/backup`, `/update`,
  `/revoke` with an allowlist and confirmations.
- **Security:** CSP, logout CSRF, CSV formula-injection protection, service-table pruning,
  TOTP/2FA, trusted proxies, audit trail.
- **IP limits:** subscription guard by unique IPs (hashes, notify/suspend, automatic restore) and
  a global nftables limit with explicit confirmation.
- **Scanner Shield:** per-install random traps (15–30 ports), nftables detection, bans only on
  the mieru/trap ports, automatic disable on conflict.
- **Docs and release:** README, documentation, screenshots, links, installer and CLI verified;
  migrations are compatible with 0.8.x–0.13.x; a backup is recommended before upgrading.

## 0.13.2 — ровные карточки

### Русский

- Исправлено: карточки в compact-сетках (например, «Как защищена связь» и «Пароли
  пользователей» на странице нод) снова одинаковой высоты; поля и переключатели при этом
  остаются по высоте контента.

### English

- Fixed: cards in compact grids (for example “How the link is protected” and “User passwords”
  on the nodes page) are equal height again; fields and switches keep their content height.

## 0.13.1 — фикс очистки Scanner Shield

### Русский

- Исправлено: если Scanner Shield выключить в обход интерфейса (например, правкой настроек
  напрямую), таблица `inet noctra_shield` оставалась в nftables. Теперь тик и запуск панели
  удаляют её при выключенном shield.

### English

- Fixed: disabling Scanner Shield outside the UI (for example by editing the settings directly)
  left the `inet noctra_shield` table in nftables. The tick and panel startup now remove it while
  the shield is off.

## 0.13.0 — Scanner Shield

### Русский

- **Scanner Shield.** Ловушечные порты генерируются случайно при первой установке: 15–30
  уникальных закрытых портов из диапазона 20000–65000, без пересечения с mieru, панелью,
  SSH и занятыми портами. Ядро через nftables записывает IP, стучавшиеся в ловушки; в режиме
  бана они блокируются только на портах mieru и ловушках — панель и SSH не затрагиваются.
- Режимы «только наблюдать» и «банить», окно детекта, срок бана, whitelist IP/CIDR
  (текущий IP админа добавляется автоматически), включение с предупреждением и подтверждением.
- Перегенерация ловушек (только при выключенном shield), список банов с остатком времени,
  разбан по IP и «разблокировать всё», аудит и Telegram-событие «Scanner Shield».
- Если ловушка позже совпадёт с портом mieru/панели или будет занята другим сервисом,
  shield сам выключается и присылает алерт.
- Ограничение: ловушки ловят массовые сканеры и перебор диапазонов; точечное probing реальных
  портов mieru неотличимо от клиентов. Mieru и подписки не меняются.

### English

- **Scanner Shield.** Trap ports are generated randomly on the first install: 15–30 unique
  closed ports in 20000–65000, never overlapping mieru, the panel, SSH or busy ports. The kernel
  records scanner IPs via nftables; in ban mode they are blocked only on the mieru and trap
  ports — the panel and SSH are untouched.
- Monitor and ban modes, detection window, ban duration, IP/CIDR whitelist (the admin's current
  IP is added automatically), enabling with a warning and explicit confirmation.
- Trap regeneration (only while off), ban list with remaining time, per-IP unban and “Unban all”,
  audit and the “Scanner Shield” Telegram event.
- If a trap later collides with a mieru/panel port or is taken by another service, the shield
  disables itself and alerts the administrator.
- Limitation: traps catch mass scanners and range sweeps; targeted probing of the real mieru
  ports is indistinguishable from clients. mieru and subscriptions are unchanged.

## 0.12.0 — лимиты IP / IP limits

### Русский

- **Защита подписки.** Панель считает уникальные IP, с которых скачивают подписку, за настраиваемое
  окно (по умолчанию 5 адресов за 24 ч). IP хранятся только как HMAC-хэши и удаляются через 7 дней;
  пока защита выключена, запись не ведётся. Действия: уведомлять или приостановить доступ
  с автовозвратом (и продлением паузы, если лимит всё ещё превышен). Есть исключения IP/CIDR,
  уведомления в Telegram (событие «Лимиты IP»), аудит и баннер в карточке пользователя.
- **Глобальный лимит IP (nftables).** Отдельная таблица `inet noctra_guard` ограничивает число
  уникальных адресов на портах mieru. Режимы «наблюдение» и «ограничение»; включение требует
  подтверждения после предупреждения. Выключение удаляет только таблицу панели и не трогает
  остальной firewall. Если `nft` недоступен, ограничение не включается, наблюдение работает.
- Документация: новый раздел [«Лимиты IP»](docs/ru/guard.md) (RU/EN), обновлены возможности.
- Честное ограничение: mieru 3.40 не отдаёт привязку активных сессий к пользователю, поэтому
  per-user лимит одновременных IP/сессий не реализован — только защита подписки и глобальный лимит.

### English

- **Subscription guard.** Counts unique IPs fetching a user subscription within a configurable
  window (5 addresses per 24 h by default). IPs are stored only as HMAC hashes and are deleted
  after 7 days; nothing is recorded while the guard is off. Actions: notify or suspend access with
  automatic restore (extended while the limit is still exceeded). Includes IP/CIDR exceptions,
  Telegram notifications (“IP limits” event), audit and a user-page banner.
- **Global IP limit (nftables).** A dedicated `inet noctra_guard` table caps the number of unique
  addresses on the mieru ports. Monitor and enforce modes; enabling requires a warning and explicit
  confirmation. Disabling removes only the panel table and leaves the rest of the firewall intact.
  Without `nft` enforce mode is unavailable; monitoring still works.
- Docs: new [IP limits](docs/en/guard.md) section (RU/EN), capability table updated.
- Honest limitation: mieru 3.40 does not expose active-session-to-user mapping, so a true per-user
  concurrent IP/session limit is not implemented — only the subscription guard and global limit.

## 0.11.2 — выравнивание интерфейса / UI alignment (в разработке / in development)

### Русский

- **«Подключения»**: панель «Сохранить и применить» больше не выглядит отдельной непонятной
  карточкой — она перенесена внутрь «Правил маршрутизации» и подписана «Прокси и правила».
- **«Пользователи»**: поля массовых операций (дней, лимит, тег) больше не разъезжаются —
  степпер чисел учитывает flex-строку и не растягивается на всю ширину.
- **«Дробление TCP»**: переключатель вынесен из сетки; «Зерно узора» и «Макс. пауза» встали
  ровной парой — на страницах «Сервер» и в форме ноды.
- **«Завершить все сессии»** и другие блоки-переключатели: compact-сетки больше не растягивают
  элементы по высоте (`align-items: start`), пустых зон в карточках не осталось.
- **«Диагностика» → «Диагностика mieru»**: навигация и заголовок страницы (RU/EN).
- **Быстрый старт**: первый пункт сокращён — «Установите Noctra UI (mita устанавливается автоматически)».

### English

- **Connections**: the “Save and apply” bar no longer looks like an unrelated card — it lives
  inside the routing rules card and is labelled “Proxies and rules”.
- **Users**: bulk-operation fields (days, limit, tag) no longer break the row — the number stepper
  now respects the flex row instead of taking the full width.
- **TCP fragmentation**: the toggle moved out of the grid; “Pattern seed” and “Max pause” form an
  even pair on the Server page and in the node form.
- **“Sign out all sessions”** and other switch rows: compact grids no longer stretch items to equal
  height (`align-items: start`), so the empty space is gone.
- **“Diagnostics” → “mieru diagnostics”**: navigation and page title (RU/EN).
- **Quick start**: the first step is shorter — “Install Noctra UI (mita is installed automatically)”.

## 0.11.1 — помощник маршрутов и единые степперы / route assistant and unified steppers (в разработке / in development)

### Русский

- **Исправлен помощник маршрутов**: inline-скрипт блокировался CSP (`script-src 'self'`), поэтому
  кнопка не отвечала. Логика перенесена в `app.js`; кнопка и клавиша Enter работают.
- **Переименования**: «Объяснитель маршрута» → «Помощник маршрутов», текст «объяснит» →
  «подскажет», кнопка «Объяснить» → «Показать».
- **Единые степперы чисел**: у всех `input[type=number]` (MTU, порты, квоты, seed/padding и т. д.)
  нативные стрелки скрыты и заменены кнопками в стиле панели; учитываются `min`/`max`/`step`
  и события форм (пометка несохранённых изменений).
- **Та же CSP-проблема исправлена у диагностики нод и лога раскатки**: их inline-скрипты тоже
  были заблокированы; теперь логика в `app.js`, лог задач использует общий поллер.
- **Регресс-тест**: ни один шаблон не содержит inline `<script>`.

### English

- **The route assistant is fixed**: its inline script was blocked by the CSP (`script-src 'self'`),
  so the button did nothing. The logic moved to `app.js`; the button and Enter now work.
- **Renames**: “Route explainer” → “Route assistant”, “explains” → “will show”, the button
  “Explain” → “Show”.
- **Unified number steppers**: every `input[type=number]` (MTU, ports, quotas, seed/padding, …)
  hides the native arrows and gets panel-styled buttons; `min`/`max`/`step` and form events
  (unsaved-changes marker) are respected.
- **The same CSP issue is fixed for node diagnostics and the rollout job log**: their inline
  scripts were blocked too; the logic now lives in `app.js` and the job log uses the shared poller.
- **Regression test**: no template contains an inline `<script>`.

## 0.11.0 — админ-команды в Telegram / Telegram admin commands (в разработке / in development)

### Русский

- **Админ-команды через Telegram**: `/status`, `/nodes`, `/diag`, `/sync [нода]`, `/backup`,
  `/update`, `/revoke <нода>`, `/help`. Работают только из отдельного allowlist **личных чатов**
  и по умолчанию выключены.
- **Подтверждение опасных действий**: установка обновления панели и отзыв пользователей
  выполняются после нажатия inline-кнопки. Подтверждение живёт 2 минуты, привязано к чату
  и одноразово.
- **Аудит**: каждая команда и решение пишутся как `telegram:<chat_id>`.
- **Общая функция обновления** `performPanelUpdate` — один и тот же путь для веб-панели и бота.
- **Bot API**: inline-кнопки, `answerCallbackQuery`, `editMessageText`; polling получает
  `callback_query`.
- **Настройки**: блок «Админ-команды» с предупреждением о рисках; строгая проверка chat ID
  (опечатка в списке больше не игнорируется молча).
- Документация: раздел «Админ-команды» (команды и безопасность), обновлены ограничения
  и таблица возможностей.
- Тесты: allowlist/только-личные-чаты/выключенный тумблер, `/status`, создание кнопки
  подтверждения, чужой чат не расходует подтверждение, истёкшее действие, `/help`.

### English

- **Telegram admin commands**: `/status`, `/nodes`, `/diag`, `/sync [node]`, `/backup`,
  `/update`, `/revoke <node>`, `/help`. They work only from a separate **private-chat**
  allowlist and are disabled by default.
- **Dangerous actions require confirmation**: panel updates and user revocation run only after
  an inline button press. A confirmation lives for 2 minutes, is bound to the chat and is
  single-use.
- **Audit**: every command and decision is written as `telegram:<chat_id>`.
- **Shared update flow** `performPanelUpdate` — the same path for the web panel and the bot.
- **Bot API**: inline keyboards, `answerCallbackQuery`, `editMessageText`; polling now receives
  `callback_query` updates.
- **Settings**: an “Admin commands” block with a risk warning; strict chat ID validation
  (a typo in the list is no longer silently ignored).
- Docs: an “Admin commands” section (commands and security), updated limitations and the
  capabilities table.
- Tests: allowlist / private-only / disabled toggle, `/status`, confirmation keyboard creation,
  a foreign chat cannot consume a confirmation, expired actions, `/help`.

## 0.10.1 — аудит интерфейса и безопасность / UI and security audit (в разработке / in development)

### Русский

- **PWA-кэш версионирован**: имя кэша service worker содержит версию панели, поэтому после обновления
  не остаются старые css/js.
- **CSV-экспорт защищён от формул**: значения, начинающиеся с `=`, `+`, `-`, `@`, таба или CR,
  экранируются апострофом.
- **Строгий редирект после смены языка/темы**: разрешены только относительные пути и точный
  same-origin Referer (устранён обход по подстроке хоста).
- **CSRF на выходе**: POST `/logout` с активной сессией требует CSRF-токен.
- **Ошибки рендера больше не утекают в ответ**: внутренние детали пишутся в лог, пользователь видит
  общее сообщение.
- **Недостающие строки интерфейса**: `users.format`, `settings.validation`, `users.exists`;
  при дубле логина показывается понятное «пользователь уже существует».
- **Обслуживание**: автоматическая очистка неудачных попыток входа (24 ч), просроченных 2FA-челленджей,
  аудита старше 180 дней и завершённых фоновых задач (1 ч в памяти).
- **mita**: версия проверяется по формату перед установкой (защита от некорректного ввода).
- Документация: таблица флагов запуска панели и раздел «Сроки хранения данных».

### English

- **The PWA cache is versioned**: the service worker cache name embeds the panel version, so a new
  release never keeps serving stale css/js.
- **CSV export is formula-safe**: values starting with `=`, `+`, `-`, `@`, tab or CR are prefixed
  with an apostrophe.
- **Strict redirect after language/theme changes**: only relative paths and an exact same-origin
  Referer are allowed (the host-substring bypass is fixed).
- **CSRF on logout**: POST `/logout` with an active session now requires the CSRF token.
- **Render errors no longer leak**: internal details go to the log, the user sees a generic message.
- **Missing UI strings added**: `users.format`, `settings.validation`, `users.exists`; a duplicate
  login now shows a clear “user already exists” message.
- **Housekeeping**: automatic cleanup of failed logins (24h), expired 2FA challenges, audit entries
  older than 180 days and finished background jobs (1h in memory).
- **mita**: the version string is validated before installation.
- Docs: a panel runtime flags table and a “Data retention” section.

## 0.10.0 — Telegram-бот и метрики нод / Telegram bot and node metrics (в разработке / in development)

### Русский

- **Telegram-бот (по умолчанию выключен)**: уведомления администратору — обновление панели и mita,
  ошибки бэкапа, статусы нод (offline/degraded/снова online), авто-откат сети, просроченные
  пользователи. Повторы подавляются кулдаунами.
- **Самообслуживание пользователей**: `/start <код>` возвращает Hiddify/Clash/client.json ссылки,
  страницу с QR, трафик за сутки и 30 дней, лимит и срок действия. Бот отвечает только по коду
  подписки и не знает других пользователей.
- **Безопасность**: токен бота хранится в `panel.db` зашифрованным, не показывается после
  сохранения; поддержка HTTP/HTTPS-прокси для доступа к api.telegram.org; кнопка тестового
  сообщения; настройка событий галочками.
- **Метрики для мониторинга**: `noctra_nodes_total/online/degraded/offline/drift`,
  `noctra_mita_update_available`, `noctra_backup_age_seconds`; все метрики получили `# HELP`/`# TYPE`.
- **Zabbix-шаблон** дополнен items для состояния нод, mita-обновления и возраста бэкапа, а также
  триггерами «node offline», «node degraded», «mita update», «backup старше 48 часов».
- Документация: новая страница «Telegram-бот», обновлён «Мониторинг» (метрики, локальный
  листенер без токена, расширенный шаблон).

### English

- **Telegram bot (disabled by default)**: admin notifications for panel and mita updates, backup
  failures, node statuses (offline/degraded/online again), network auto-rollback and expired users.
  Duplicate notifications are suppressed with cooldowns.
- **User self-service**: `/start <code>` returns Hiddify/Clash/client.json links, the QR page,
  traffic for the last day and 30 days, the limit and the expiry date. The bot answers only for a
  subscription code and knows nothing about other users.
- **Security**: the bot token is stored encrypted in `panel.db` and never shown after saving;
  HTTP/HTTPS proxy support for api.telegram.org; a test-message button; per-event toggles.
- **Monitoring metrics**: `noctra_nodes_total/online/degraded/offline/drift`,
  `noctra_mita_update_available`, `noctra_backup_age_seconds`; every metric now carries
  `# HELP`/`# TYPE`.
- **The Zabbix template** now covers node state, mita updates and backup age, with additional
  triggers: “node offline”, “node degraded”, “mita update”, “backup older than 48 hours”.
- Docs: a new “Telegram bot” page and an updated “Monitoring” page (metrics, the tokenless local
  listener, the extended template).

## 0.9.5 — словарь для новичков / beginner glossary (в разработке / in development)

### Русский

- **Словарь простыми словами** на страницах «Ноды» и «Подключения»: mita, нода, агент,
  подписка, TCP/UDP, MTU, traffic pattern, multiplexing, handshake mode, AUTO (failover),
  каскад, ревизия, окно подтверждения и статус degraded — коротко и без жаргона.
- **Таблица «Возможности и ограничения 0.9.x»** в документации: что уже работает и какие
  ограничения важно знать до настройки (квоты per-server, нет HA, egress не синхронизируется).

### English

- **Plain-language glossary** on the Nodes and Connections pages: mita, node, agent,
  subscription, TCP/UDP, MTU, traffic pattern, multiplexing, handshake mode, AUTO (failover),
  cascade, revision, confirmation window and degraded status — short and jargon-free.
- **A “Capabilities and limitations 0.9.x” table** in the documentation: what already works and
  which limits matter before setup (per-server quotas, no HA, egress is not synchronised).

## 0.9.4 — правки интерфейса и changelog обновлений / UI fixes and update changelog (в разработке / in development)

### Русский

- **«Тестовая нода» вместо «Canary-нода»**: понятное название и подсказка, что при ошибке
  откатывается только тестовая нода.
- **Порт агента больше не фиксируется в описаниях**: тексты и примеры используют плейсхолдеры,
  порт выбирает пользователь при `noctra-node init`; CLI-дефолт не менялся.
- **«Что нового» показывает changelog предлагаемой версии**: для beta — секция `CHANGELOG.md`
  по коммиту релиза, для stable — заметки релиза (или CHANGELOG, если тело пустое). Заметки
  привязаны к версии, ссылка «Что нового» скрыта, когда обновления нет; заголовок beta содержит
  короткий коммит.
- **TLS-карточка**: подписи и значения больше не склеиваются («ИздательCN=…» → отдельные строки).
- **QR-коды**: между карточками появился отступ; QR заблюрены и открываются по клику
  (клавиатура тоже работает) — защита от подсматривания.
- **Раскатка сети**: MTU теперь опционален (пусто — не менять), карточка скрыта, если нет
  включённых нод.
- **Локализация**: убраны захардкоженные русские строки (dashboard, diagnostics, матрица
  совместимости, объяснитель маршрута, детали диагностики); плейсхолдер имени ноды нейтральный.
- **Автобэкапы**: галочка «перед обновлением» выровнена как в «Подключениях».
- **Сравнение**: на странице «Ноды» добавлена таблица «Ноды, каскад и доп. серверы — в чём разница».
- Бейдж «не доставлено» показывается только для включённых нод; формулировка health-note обновлена.

### English

- **“Test node” instead of “Canary node”**: clearer naming; the hint explains that only the test
  node is rolled back on failure.
- **The agent port is no longer pinned in descriptions**: texts and examples use placeholders; the
  port is chosen during `noctra-node init` (the CLI default is unchanged).
- **“What's new” shows the changelog of the offered version**: beta — the `CHANGELOG.md` section at
  the release commit; stable — the release body (or CHANGELOG when the body is empty). Notes are
  bound to the version, the link is hidden when no update is available, and the beta title includes
  the short commit.
- **TLS card**: labels and values no longer stick together (“IssuerCN=…” → separate lines).
- **QR codes**: cards are spaced; QR images are blurred and revealed on click (keyboard works too).
- **Network rollout**: MTU is optional (empty keeps the current value); the card is hidden when no
  nodes are enabled.
- **Localization**: removed hardcoded Russian strings (dashboard, diagnostics, compatibility matrix,
  route explainer, diagnostic details); the node name placeholder is neutral.
- **Automatic backups**: the “before update” checkbox is aligned like on the Connections page.
- **Comparison**: the Nodes page now has a “Nodes, cascade and extra servers — what is the
  difference” table.
- The “not delivered” badge is shown only for enabled nodes; the health-note wording is updated.

## 0.9.3 — достоверная синхронизация нод / reliable node sync (в разработке / in development)

### Русский

- **Честные статусы нод**: `online` только когда агент подтверждает работающий mita (`RUNNING`)
  и активный systemd; новый статус `degraded` — агент отвечает, но mita не обслуживает;
  `offline` — агент недоступен. Health больше не рапортует `ok`, если статус получить не удалось.
- **Проверенное применение**: после `Start` агент перепроверяет состояние mita и возвращает ошибку,
  если `RUNNING` не достигнут; пустой список пользователей подтверждается остановкой mita.
- **Сериализация применения на агенте**: параллельные `/v1/sync` выполняются последовательно,
  пересекающиеся перезаписи конфигурации исключены.
- **Ревизии синка**: панель отправляет хеш желаемого снимка (`desired_revision`), агент возвращает
  применённый (`applied_revision`); в карточке ноды появился бейдж «не доставлено», диагностика
  показывает расхождение. Повторный проход после занятой волны больше не теряется (`pending`).
- **Commit-confirm и откат**: изменение портов/MTU/traffic pattern открывает 10-минутное окно
  подтверждения; без подтверждения панель автоматически возвращает предыдущую сеть и синхронизирует ноду.
- **Canary-раскатка**: «Раскатка сети на все ноды» применяет настройки сначала к canary-ноде,
  проверяет mita и TCP-порты с панели, и только затем к остальным; прогресс — в журнале задачи.
- **Диагностический паспорт**: пошаговая проверка ноды в интерфейсе (агент → mita → ревизия →
  число пользователей → TCP-порты с сервера панели) с честной оговоркой о границах проверки.
- **Объяснитель маршрута**: введите домен и формат подписки — панель разберёт, какое правило
  сработает (custom direct/proxy/block, каскад, AUTO) и через какие серверы пойдёт трафик.
- **Инспектор совместимости**: матрица «клиент × формат подписки» по фактическим генераторам
  и предупреждения о текущей конфигурации (пароли нод, неприменённые изменения, лимит серверов).
- **Квоты**: явная формулировка в интерфейсе — квоты и трафик считаются отдельно на каждом сервере
  и не суммируются.
- **Устойчивость**: rate-limit подписок (120 запросов/мин на IP), ограничение памяти лимитера
  enrollment, CI для ветки `dev`, актуализирована документация по `/metrics`.

### English

- **Honest node statuses**: `online` only when the agent confirms mita `RUNNING` with active systemd;
  new `degraded` status means the agent is reachable but mita is not serving; `offline` means the
  agent is unreachable. Health no longer reports `ok` when the status cannot be read.
- **Verified apply**: after `Start` the agent re-checks mita and fails if `RUNNING` is not reached;
  an empty user list is confirmed by stopping mita.
- **Serialized applies**: concurrent `/v1/sync` requests run sequentially on the agent; overlapping
  config rewrites are impossible.
- **Sync revisions**: the panel sends a hash of the desired snapshot (`desired_revision`) and the
  agent echoes the applied one (`applied_revision`); the node card shows a “not delivered” badge and
  diagnostics reveal drift. A repeat pass after a busy wave is no longer dropped (`pending`).
- **Commit-confirm and rollback**: changing ports/MTU/traffic pattern opens a 10-minute confirmation
  window; without confirmation the panel restores the previous network and re-syncs the node.
- **Canary rollout**: “Roll network settings to all nodes” applies to the canary node first, checks
  mita and TCP ports from the panel, then applies to the rest; progress is shown as a job log.
- **Diagnostic passport**: a staged node check in the UI (agent → mita → revision → user count →
  TCP ports from the panel host) with an explicit note about the scope of the check.
- **Route explainer**: enter a domain and subscription format; the panel explains which rule matches
  (custom direct/proxy/block, cascade, AUTO) and which servers carry the traffic.
- **Compatibility inspector**: a client × subscription-format matrix grounded in the actual
  generators, plus warnings about the current configuration (node passwords, undelivered changes,
  server limits).
- **Quotas**: the UI now states explicitly that quotas and traffic are counted per server and are
  not aggregated.
- **Hardening**: subscription rate limit (120 requests/min per IP), bounded enrollment limiter
  memory, CI for the `dev` branch and corrected `/metrics` documentation.

## 0.9.2 — одноразовый код подключения ноды / one-time node enrollment (в разработке / in development)

### Русский

- **Два варианта подключения ноды**: вставить готовый токен из `noctra-node init` или выбрать
  «Одноразовый код» и выполнить готовую команду `noctra-node init --panel ... --code ...`.
- Агент сам регистрируется в панели, получает постоянный токен и передаёт fingerprint сертификата;
  вручную копировать `Token`/`Fingerprint` не нужно.
- Код действует 15 минут, хранится в базе только как SHA-256, используется один раз и показывается
  в интерфейсе ровно один раз.
- Публичный endpoint регистрации защищён rate-limit и не раскрывает, существует ли код.
- В блоке «Как подключить ноду» исправлена двойная нумерация и добавлены два варианта инструкции.
- Для самоподписанного сертификата панели поддерживается `--panel-ca`; `--panel` обязателен с HTTPS.

### English

- **Two node connection methods**: paste an existing token from `noctra-node init`, or choose
  “One-time code” and run the generated `noctra-node init --panel ... --code ...` command.
- The agent registers with the panel itself, receives a permanent token and reports its certificate
  fingerprint; no manual `Token`/`Fingerprint` copying.
- The code is valid for 15 minutes, stored only as a SHA-256 hash, used once and shown once in the UI.
- The public enrollment endpoint is rate-limited and does not reveal whether a code exists.
- The “How to connect a node” block no longer duplicates list numbers and now documents both methods.
- Self-signed panel certificates are supported with `--panel-ca`; `--panel` must use HTTPS.

## 0.9.1 — доступ по нодам, health-check и сетевые настройки / node access, health and network sync (в разработке / in development)

### Русский

- **Доступ пользователей по нодам**: режим «все активные» или «только выбранные»; на ноду уходят
  только разрешённые пользователи и только их per-node пароли.
- **Health-check**: нода вне подписки, если она offline или не проверялась более 15 минут; фоновая
  проверка и кнопка «Проверить» обновляют статус.
- **Синхронизация сети**: панель применяет порты mita, MTU и traffic pattern на ноде через агент.
  При изменении сети mita перезапускается; egress и каскады не синхронизируются.
- В форме ноды появились выбор пользователей, MTU и traffic pattern; добавлены понятные подсказки.
- **Совместимость**: старые ноды без сохранённых сетевых настроек при синхронизации сохраняют
  локальные порты/MTU/traffic pattern до первого сохранения формы ноды.

### English

- **Per-node user access**: all active users or selected users only; a node receives only allowed
  users and only their per-node passwords.
- **Health check**: a node is excluded from subscriptions when offline or not checked for 15 minutes;
  background checks and the Check button refresh the status.
- **Network sync**: the panel applies mita ports, MTU and traffic pattern through the agent. Changing
  the network restarts mita; egress and cascades are not synchronised.
- The node form now has user selection, MTU and traffic pattern fields with clear guidance.
- **Compatibility**: old nodes without stored network settings keep their local ports/MTU/traffic
  pattern until the node form is saved once.

## 0.9.0 — управляемые ноды / managed nodes (в разработке / in development)

### Русский

- Включает мультисерверные подписки из 0.8.6: статические дополнительные серверы, Clash/mihomo
  `AUTO`, Hiddify `urltest` и несколько профилей `client.json`.
- **Агент `noctra-node`**: отдельный бинарник для удалённого сервера. Принимает только HTTPS-запросы
  `/v1/health` и `/v1/sync`, не выполняет shell-команды и не знает о других нодах.
- **Защита канала**: у каждой ноды свой токен, SHA256 pinning сертификата, опциональный allowlist
  IP/CIDR. Панель не использует SSH и не хранит root-ключи от нод.
- **Изоляция нод**: пользователь получает отдельный сгенерированный пароль на каждой ноде; нода A
  не может использовать пароль ноды B. Адреса и токены других нод ей не передаются.
- **Раздел «Ноды»**: добавление, проверка, синхронизация, отзыв пользователей, включение в подписку
  и удаление; понятные подсказки по установке агента и firewall.
- **Синхронизация пользователей**: активные пользователи, квоты, сроки и разрешения частных IP
  автоматически отправляются на включённые ноды; отключённые и истёкшие пользователи удаляются.
- **Подписки**: управляемые ноды входят в Clash/mihomo/Hiddify с per-node паролями и `AUTO`;
  native `client.json` разделяет профили, если пароли различаются.
- **Ротация**: смена локального пароля, удаление пользователя и кнопка «Отозвать пользователей»
  отзывают доступ на нодах.
- Новые endpoint'ы и ноды входят в резервные копии; ключи шифруются panel.db.
- **Ограничения**: сетевые порты mita на ноде пока задаются локально; панель синхронизирует
  пользователей, но не egress/каскады и не обновляет mita на ноде. Квоты и трафик считаются
  на каждой ноде отдельно и не суммируются. Все активные пользователи синхронизируются на все
  включённые ноды; выборочного доступа к отдельным нодам пока нет.

### English

- Includes the 0.8.6 multi-server subscriptions: static extra servers, Clash/mihomo `AUTO`,
  Hiddify `urltest` and multiple `client.json` profiles.
- **`noctra-node` agent**: a separate remote-server binary. It exposes only HTTPS `/v1/health` and
  `/v1/sync`, executes no shell commands and knows nothing about other nodes.
- **Channel security**: a token per node, SHA256 certificate pinning and an optional IP/CIDR allowlist.
  The panel does not use SSH and stores no root keys for nodes.
- **Node isolation**: each node receives a separate generated password per user; node A cannot reuse
  node B's password. It never receives other nodes' addresses or tokens.
- **Nodes UI**: add, check, sync, revoke users, include in subscription and remove nodes, with clear
  agent installation and firewall guidance.
- **User sync**: active users, quotas, expiry and private-IP permissions are sent to enabled nodes;
  disabled and expired users are removed.
- **Subscriptions**: managed nodes are included in Clash/mihomo/Hiddify with per-node passwords and
  `AUTO`; native `client.json` splits profiles when passwords differ.
- **Rotation**: a local password change, user deletion or the Revoke users button removes access on
  nodes.
- Endpoints and nodes are included in backups; secrets are encrypted in panel.db.
- **Limits**: mita network ports on a node are still configured locally; the panel syncs users but not
  egress/cascades and does not update mita on the node. Quotas and traffic are counted per node and
  are not aggregated. Every active user is sent to every enabled node; per-node user selection is
  not implemented yet.

## 0.8.6 — мультисерверные подписки / multi-server subscriptions (в разработке / in development)

### Русский

- **Дополнительные серверы в подписке**: до 10 endpoint’ов в **Подключения → Дополнительные серверы**.
  Каждый сервер задаётся именем, IP/доменом и TCP/UDP-портами; его можно временно отключить.
- **Clash/mihomo failover**: при наличии нескольких серверов генерируется группа `AUTO` типа
  `fallback` с health-check и выбирается по умолчанию. При одном сервере формат подписки не меняется.
- **Hiddify/sing-box**: несколько mieru outbounds и группа `urltest` `AUTO` для клиентов,
  которые поддерживают sing-box-группы.
- **Официальный `client.json`**: все дополнительные серверы попадают в список `servers` одного профиля.
- **Нативные ссылки**: короткая Hiddify-ссылка и `mierus://` содержат только текущий сервер;
  стандартная `mieru://`-ссылка включает все серверы и импортируется как один профиль.
- **Границы функции**: панель не управляет удалёнными нодами и не проверяет их здоровье. На каждом
  сервере должен быть создан пользователь с тем же логином и паролем; failover выполняет клиент.
  Квоты, трафик, срок действия и отключение пользователя действуют только на текущем сервере;
  при смене пароля, отключении или удалении пользователя повторите это на каждом сервере.
  Список endpoint’ов общий для всех пользователей.
- Добавлена миграция SQLite для endpoint’ов; список входит в резервные копии панели.

### English

- **Additional subscription servers**: up to 10 endpoints under **Connections → Additional servers**.
  Each endpoint has a name, IP/domain and TCP/UDP ports and can be temporarily disabled.
- **Clash/mihomo failover**: with multiple servers the panel emits an `AUTO` `fallback` group with
  a health check and selects it by default. With one server the subscription output is unchanged.
- **Hiddify/sing-box**: multiple mieru outbounds and an `AUTO` `urltest` group for clients that
  support sing-box groups.
- **Official `client.json`**: all additional servers are included in the `servers` list of one profile.
- **Native links**: the short Hiddify link and `mierus://` contain the current server only; the
  standard `mieru://` link contains all servers and imports as one profile.
- **Scope**: the panel does not manage or health-check remote nodes. The same username and password
  must exist on every server; failover is performed by the client. Quotas, traffic, expiry and user
  disabling apply only to the current server; the endpoint list is shared by all users.
- Added the SQLite endpoint migration; the list is included in panel backups.

## 0.8.5 — production release / production

### Русский

- Промышленный выпуск после 0.8.1: TOTP/2FA, доверенные прокси и реальный IP, отдельный путь подписок.
- Новый режим «Россия напрямую» для Clash/mihomo, зеркало MIT-правил и пользовательские direct/proxy/block списки.
- Локальный `--local-addr` для `/healthz` и `/metrics`; публичные endpoint'ы сохранены для совместимости.
- Новые установки по умолчанию используют «Россия напрямую»; существующие установки сохраняют прежний режим.
- Нейтральный экран входа и обновлённая документация.

### English

- Production release after 0.8.1: TOTP/2FA, trusted proxies and real client IP, a separate subscriptions path.
- Russia-direct mode for Clash/mihomo, an MIT rules mirror and custom direct/proxy/block lists.
- Optional local `--local-addr` for `/healthz` and `/metrics`; public endpoints remain for compatibility.
- New installations default to Russia direct; existing installations keep their previous mode.
- Neutral sign-in screen and updated documentation.

## 0.8.1 — безопасность и клиентская маршрутизация / security and client routing

### Русский

- **TOTP/2FA**: вход по коду из приложения-аутентификатора, одноразовые резервные коды, защита от повтора, сброс через `sudo noctra-ui`.
- **Доверенные прокси**: `X-Forwarded-For` и `X-Forwarded-Proto` читаются только от разрешённых IP/CIDR; исправлены реальный IP для rate-limit и `Secure` cookie за Caddy/nginx.
- **Отдельный путь подписок**: настраиваемый `sub_base_path`, старые `/sub/...` ссылки продолжают работать.
- **Россия напрямую**: новый режим подписки для Clash/mihomo с российскими доменами/IP, DNS и rule-providers.
- **Зеркало правил**: MIT-совместимые списки скачиваются в панель и раздаются по `/{sub}/rules/...`; GPL/безлицензионные источники не зеркалируются.
- **Свои правила маршрутизации**: direct/proxy/block списки в настройках.
- **Локальные health/metrics**: отдельный loopback-адрес `--local-addr` для Zabbix/Prometheus.
- **Нейтральный экран входа**: без названия панели и favicon до аутентификации.

### English

- **TOTP/2FA**: authenticator-app sign-in, one-time recovery codes, replay protection and reset via `sudo noctra-ui`.
- **Trusted proxies**: `X-Forwarded-For` and `X-Forwarded-Proto` are accepted only from configured IP/CIDR; fixes real client IP for rate limiting and `Secure` cookies behind Caddy/nginx.
- **Separate subscriptions path**: configurable `sub_base_path`; legacy `/sub/...` links keep working.
- **Russia direct**: new Clash/mihomo subscription mode with Russian domains/IPs, DNS and rule providers.
- **Rules mirror**: MIT-compatible lists are downloaded by the panel and served at `/{sub}/rules/...`; GPL/no-license sources are not mirrored.
- **Custom routing lists**: direct/proxy/block lists in settings.
- **Local health/metrics**: optional loopback `--local-addr` listener for Zabbix/Prometheus.
- **Neutral sign-in screen**: no panel name or favicon before authentication.

## 0.8.0 — стабильный релиз / stable release

**Установка / Install**

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/main/install.sh | sudo bash
```

### Русский

- Стабильный релиз, объединяющий изменения 0.7.1–0.7.5.
- Каскад серверов A → B: весь трафик, выбранные домены/IP или **только по правилам**.
- Действие правила **«Через каскад»**: отдельное правило можно направить на выходной B без включения каскада для всего трафика.
- Понятный приоритет: ваши правила → автоматическое правило каскада → напрямую; fail closed при недоступном каскаде.
- Именованные правила, импорт списков (Keenetic, ClashX, sing-box, MikroTik, Amnezia и другие), автоматическое разбиение больших списков и отключение отдельных правил.
- Обновлены страница «Подключения», карточка рекомендаций на странице «Сервер» и документация с FAQ.

### English

- Stable release combining the 0.7.1–0.7.5 changes.
- Server cascade A → B: all traffic, selected domains/IPs, or **only via rules**.
- **Via cascade** rule action: send one rule through exit B without routing all traffic through the cascade.
- Clear priority: your rules → automatic cascade rule → direct; fail closed when the cascade is unavailable.
- Named rules, list import (Keenetic, ClashX, sing-box, MikroTik, Amnezia and more), automatic splitting of large lists and per-rule disable.
- Updated Connections page, the Server recommendations card and the documentation with an FAQ.

## 0.7.5 — в разработке / in development

### Русский

- Добавлено действие правила **«Через каскад»**: конкретное правило можно направить на выходной сервер B без включения каскада «весь трафик».
- Добавлен режим каскада **«Только по правилам»**: создаётся только локальный прокси, автоматическое правило не добавляется.
- Обновлены карточка рекомендаций на странице «Сервер», подсказки в «Подключениях» и документация: приоритет правил, пример YouTube через B и FAQ по каскаду.
- Действие «Через каскад» требует включённого каскада; панель не даёт выключить или удалить активный каскад, пока такое правило включено (fail closed).

### English

- Added the **Via cascade** rule action, so a specific rule can use exit server B without enabling all-traffic cascade routing.
- Added the **Only via rules** cascade mode: only the local proxy is created, and no automatic rule is added.
- Updated the Server recommendations card, Connections help and documentation: rule priority, a YouTube-through-B example and a cascade FAQ.
- The Via cascade action requires an enabled cascade; the panel rejects disabling or deleting the active cascade while such a rule is enabled (fail closed).

## 0.7.4 — в разработке / in development

### Русский

- Исправлено выравнивание чекбокса «Состояние» в карточке каскада: теперь он центрируется так же, как в правилах.

### English

- Fixed vertical alignment of the **State** checkbox in the cascade card; it is now centered like the rule state checkbox.

## 0.7.3 — в разработке / in development

### Русский

- Название правила стало обязательным: правило с доменами/IP без имени не сохраняется.
- Заглушка нового правила переименована в «Новое правило».
- Примеры в подсказках и вводном блоке заменены на YouTube-домены, чтобы не путать новичков.
- Чекбокс «Включено» выровнен по центру поля состояния; кнопка «Импорт» получила акцентную подсветку.

### English

- Rule names are now required: a rule with domains/IP cannot be saved without a name.
- The new-rule placeholder is now “New rule”.
- Examples in hints and the intro use YouTube domains to avoid confusing beginners.
- The **Enabled** checkbox is vertically centered in its field; the **Import** button has an accent style.

## 0.7.2 — в разработке / in development

### Русский

- Правила подключений получили названия: можно создать группу `YouTube`, добавить в неё домены и
  IP/CIDR и выбрать одно действие. Названия хранятся только в панели и не передаются mita.
- У каждого правила появился чекбокс «Включено»; выключенные правила не попадают в конфиг mita.
- Импорт списков в правило: Text/Comma, Keenetic Routes (.bat), Keenetic KVAS, Keenetic DNS,
  Dnsmasq ipset/nfset, ClashX, Sing-box JSON, iplist JSON, MikroTik Script и Amnezia JSON.
- Крупные списки разбиваются автоматически на части по 3000 записей с именами `YouTube 1`,
  `YouTube 2`, …; показывается предупреждение с количеством частей. Для `.bat` отдельное
  предупреждение: домены и IPv6 не импортируются.
- Страница «Подключения» перестроена: приоритет «правила → каскад → напрямую», вводный блок
  сворачивается, сохранение ручных правил перенесено в нижнюю панель формы.

### English

- Connection rules can be named: create a `YouTube` group with domains and IP/CIDR entries and one
  action. Names are panel-only metadata and are not sent to mita.
- Each rule has an **Enabled** checkbox; disabled rules are not sent to mita.
- Import lists into a rule: Text/Comma, Keenetic Routes (.bat), Keenetic KVAS, Keenetic DNS,
  Dnsmasq ipset/nfset, ClashX, Sing-box JSON, iplist JSON, MikroTik Script and Amnezia JSON.
- Large lists are split automatically into parts of 3,000 entries named `YouTube 1`, `YouTube 2`, …;
  a warning shows the number of parts. `.bat` has a separate warning that domains and IPv6 are not
  imported.
- The Connections page was restructured: priority “rules → cascade → direct”, a collapsible intro and
  manual-form save moved to the bottom panel.

## 0.7.1 — в разработке / in development

### Русский

- В разделе **Подключения** появился каскад серверов: вход A передаёт исходящий трафик на
  выход B через локальный клиент mieru и зашифрованный туннель. Публичный SOCKS5 между
  серверами не используется.
- Можно выбрать маршрут «весь трафик» или только указанные домены/IP. Пользовательские
  правила проверяются раньше автоматического правила каскада.
- Активен один каскад; остальные записи можно хранить выключенными. Список прокручивается
  при большом количестве записей.
- Ссылка B хранится зашифрованной; локальный SOCKS5 слушает только `127.0.0.1`.
  Коннектор запускается отдельной systemd-службой `noctra-cascade@<id>`.
- Установщик вместе с mita ставит клиент `mieru`, необходимый для каскада.
- При активном каскаде обновление требует явного подтверждения, а автообновление панели и mieru
  приостанавливается; в окне обновления показывается предупреждение о возможном разрыве каскада.
- Добавлено руководство по каскадам.

### English

- The **Connections** section now supports a server cascade: entry A sends outbound traffic
  to exit B through a local mieru client and an encrypted tunnel. No public SOCKS5 is used
  between the servers.
- Choose “all traffic” or only the listed domains/IPs. User rules are evaluated before the
  managed cascade rule.
- One cascade is active at a time; other entries can be stored disabled. The list scrolls when
  there are many entries.
- The B link is stored encrypted; the local SOCKS5 listener binds to `127.0.0.1` only. The
  connector runs as a separate `noctra-cascade@<id>` systemd unit.
- The installer now installs the `mieru` client together with mita.
- With an active cascade, updates require explicit confirmation and panel/mieru auto-update is paused;
  the update dialog warns that cascade connections may drop.
- Added a cascade guide.

## 0.7.0 — 2026-12-06

### Русский

Релиз объединяет изменения 0.6.1–0.6.7.

- Главная страница стала серверным дашбордом: CPU и per-core, память и swap, диск и I/O, сеть,
  TCP/UDP-соединения, uptime, нагрузка, процессы, история метрик за час и live-обновление.
- В диагностике появились последние события, сворачиваемые порты и журналы, просмотр
  `netstat -tulpn` (с fallback на `ss`) и карточка **TLS-сертификата панели** с проверкой цепочки.
- Улучшен раздел «Пользователи»: поиск стал шире и выровнен по левому краю, кнопка поиска
  иконная, дублирующиеся заголовки страниц убраны.
- Кнопка «Обновления» показывается в шапке каждой страницы и подсвечивается при доступном обновлении.
- IP-сертификат Let’s Encrypt запрашивается с ключом **RSA 2048** и более короткой цепочкой
  `YR1 → Root YR → ISRG Root X1`; это совместимее со старыми браузерами.
- Проверка обновлений аккуратно обрабатывает лимит GitHub API, не показывает устаревшую beta-сборку
  и поддерживает необязательный `NOCTRA_GITHUB_TOKEN`.
- Обновлены руководства по установке, диагностике, обновлениям и клиентам.

### English

This release includes the changes from 0.6.1–0.6.7.

- The dashboard is now server-focused: CPU and per-core, memory and swap, disk and I/O, network,
  TCP/UDP sockets, uptime, load, processes, one-hour metric history and live updates.
- Diagnostics now includes recent events, collapsible ports and logs, a `netstat -tulpn` viewer
  (with an `ss` fallback) and a **panel TLS certificate** card with chain verification.
- The Users section has a wider left-aligned search, an icon-only submit button and no duplicate
  page headings.
- The Updates button is shown in the header on every page and glows when an update is available.
- Let’s Encrypt IP certificates now use an **RSA 2048** key and the shorter
  `YR1 → Root YR → ISRG Root X1` chain, which is more compatible with older browsers.
- Update checks handle GitHub API rate limits cleanly, do not show a stale beta build and support an
  optional `NOCTRA_GITHUB_TOKEN`.
- Updated the installation, diagnostics, updates and client guides.

## 0.6.7 — 2026-12-06

### Русский

- В диагностике появилась карточка **TLS-сертификата панели**: издатель, имена в SAN, срок действия и
  результат проверки цепочки. Она помогает отличить проблему сервера от старого состояния браузера.
  Карточка расположена ниже блока «Что означают показатели».
- IP-сертификат Let’s Encrypt теперь запрашивается с ключом **RSA 2048**: цепочка короче
  (`YR1 → Root YR → ISRG Root X1`) и принимается большим числом браузеров, чем ECDSA-цепочка
  Generation Y.
- Добавлена подсказка про кеш Brave/Chromium: после замены сертификата они могут продолжать
  показывать «Небезопасно», пока браузер полностью не перезапустят.
- Проверка обновлений теперь отдельно сообщает о лимите GitHub API, не оставляет старую
  beta-сборку в поле доступной версии при ошибке и не предлагает beta-релиз старше установленного
  бинарника. Для больших/общих IP поддержан необязательный `NOCTRA_GITHUB_TOKEN`.
- Документация исправлена: IP-сертификат Let’s Encrypt теперь описан как короткоживущий сертификат
  без CN, а раздел Hiddify больше не утверждает, что Let’s Encrypt не выдаёт сертификаты на IP.

### English

- Diagnostics now includes a **panel TLS certificate** card with issuer, SAN names, expiry and chain
  check result. It helps distinguish a server-side problem from stale browser state. The card is
  placed below the “What the indicators mean” section.
- The Let’s Encrypt IP certificate is now requested with an **RSA 2048** key: the chain is shorter
  (`YR1 → Root YR → ISRG Root X1`) and is accepted by more browsers than the ECDSA Generation Y chain.
- Added a note about Brave/Chromium caching: after a certificate change they may keep showing
  “Not secure” until the browser is fully restarted.
- Update checks now report GitHub API rate limits separately, clear a stale beta build from the
  available-version field on failure, and do not offer a beta release older than the installed binary.
  An optional `NOCTRA_GITHUB_TOKEN` is supported for shared/large IPs.
- Documentation fixed: the Let’s Encrypt IP certificate is now described as a short-lived certificate
  without CN, and the Hiddify section no longer says that Let’s Encrypt cannot issue IP certificates.

## 0.6.6 — 2026-12-06

### Русский

- Кнопка «Обновления» теперь отображается в шапке **каждой страницы**, а не только на главной.
  Подсветка при доступном обновлении панели или mieru сохраняется.

### English

- The Updates button is now shown in the header on **every page**, not only the dashboard. It still
  glows when a panel or mieru update is available.

## 0.6.5 — 2026-12-06

### Русский

- На главной в верхней панели добавлена небольшая кнопка «Обновления» между установкой PWA и
  переключателем языка. Она ведёт в раздел «Обновления» и подсвечивается, если доступно обновление
  панели или mieru.

### English

- Added a small Updates button to the dashboard top bar between the PWA install and language controls.
  It opens the Updates section and glows when a panel or mieru update is available.

## 0.6.4 — 2026-12-06

### Русский

- В диагностике «Прослушиваемые порты» и «Последние события» теперь сворачиваются, как «Метрики
  mieru» и «Журнал mieru».
- Добавлено окно просмотра портов: кнопка запускает `netstat -tulpn` и показывает вывод. Если
  `netstat` не установлен, используется `ss -tulpn`, а команда и результат явно подписаны.

### English

- Diagnostics now collapses Listening ports and Recent events, matching the mieru metrics and journal
  sections.
- Added a port viewer dialog: the button runs `netstat -tulpn` and shows the output. When netstat is
  not installed it falls back to `ss -tulpn`, with the command and result clearly labelled.

## 0.6.3 — 2026-12-06

### Русский

- Главная страница стала серверным дашбордом: CPU, память, диск, сеть, соединения и системная
  строка с аптаймом, нагрузкой и портами.
- Добавлена история системных метрик за один час и live-обновление карточек и sparkline-графиков.
- Показываются per-core CPU, swap, диск I/O, TCP/UDP-соединения и список процессов.
- Пользовательская таблица и последние события убраны с главной; остался компактный счётчик
  активных пользователей со ссылкой в раздел «Пользователи».
- В диагностике появились последние события, полный журнал действий свёрнут отдельно.
- Исправлен период графика трафика: API теперь действительно отдаёт 30 дней.

### English

- The dashboard is now server-focused: CPU, memory, disk, network, connections, uptime, load and ports.
- Added a one-hour system metric history with live card and sparkline updates.
- Per-core CPU, swap, disk I/O, TCP/UDP sockets and a process list are included.
- Removed the users table and recent events from the dashboard; a compact active-user counter links to
  the Users section.
- Diagnostics now shows recent events, with the full audit log in a separate collapsed section.
- Fixed the traffic chart range: the API now returns 30 days as the UI says.

## 0.6.2 — 2026-12-06

### Русский

- В поиске раздела «Пользователи» осталась одна видимая подпись «Поиск»: кнопка отправки теперь
  показывает только иконку лупы, а подпись доступна как подсказка и для экранных дикторов.

### English

- The Users search now shows the word “Search” only once: the submit button is icon-only, with the
  label kept as a tooltip and accessible name for screen readers.

## 0.6.1 — 2026-12-06

### Русский

- В разделе «Пользователи» поиск стал шире и начинается от левого края контента, на одном уровне
  с таблицей подключений. Подпись поля сокращена до «Поиск».
- Убраны дублирующиеся заголовки внутри страниц «Настройки сервера», «Подключения» и
  «SSH-терминал»: название уже показано в верхней панели.
- Обновлена документация по интерфейсу.

### English

- The Users search is wider and starts at the left content edge, aligned with the connections table.
  The field placeholder is now simply “Search”.
- Removed duplicate headings inside Server settings, Connections and the SSH terminal; the page name
  is already shown in the top bar.
- Updated the interface documentation.

## 0.6.0 — 2026-12-06

### Русский

**CLI**
- В меню «Обновить» можно выбрать панель Noctra UI, mieru-proxy или оба компонента.
- Для панели доступны стабильный и бета-каналы; mieru всегда обновляется до стабильной версии.
- Перед обновлением и переустановкой панели создаётся резервная копия. CLI использует сохранённый
  пароль бэкапа или запрашивает новый и печатает путь к архиву.
- Добавлена переустановка панели с резервной копией и перезапуском службы.
- Во всех подменю есть «Назад» и «Выход». «Выход» всегда пункт 0; в главном меню пункта «Назад» нет.

**Интерфейс**
- Пункт «Исходящие» переименован в «Подключения». Активные соединения выделены в раздел «Сессии»,
  чтобы в меню не было двух одинаковых названий.
- Кнопки в карточках обновлений выровнены, а элементы выбора и времени приведены к одной высоте.
- Обновлены подписи и подсказки в интерфейсе и документации.

**Документация**
- Обновлены руководства по установке, обновлению, бэкапам и подключениям.
- Добавлен этот список изменений; заметки к релизу публикуются из него, а не только как список коммитов.

### English

**CLI**
- The Update menu can update the Noctra UI panel, mieru-proxy, or both.
- The panel supports Stable and Beta channels; mieru always updates from Stable.
- A pre-update backup is created before updating or reinstalling. The CLI reuses the saved backup
  password or asks for a new one and prints the archive path.
- Added panel reinstall with a pre-update backup and service restart.
- Every submenu now has Back and Exit. Exit is always item 0; the main menu has no Back item.

**Interface**
- Renamed Outbounds to Connections. Active connections are now under Sessions so the sidebar has no
  duplicate labels.
- Update card buttons are aligned; select and time controls share the same height.
- Refreshed UI labels, hints and documentation.

**Documentation**
- Updated installation, update, backup and connection guides.
- Added this changelog; release notes are now published from it instead of only a commit list.
