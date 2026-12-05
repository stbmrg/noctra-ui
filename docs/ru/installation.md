# Установка

**Русский** · [English](../en/installation.md)

Noctra UI устанавливается одним shell-скриптом. Поддерживаются Ubuntu 24.04+, Debian 12+ и
RHEL-совместимые 9+ на amd64/arm64. Скрипт ставит статический бинарник, создаёт systemd-службу
и хранит все данные в `/etc/noctra-ui`.

## Требования

- доступ root (установщик пишет в `/usr/local/bin`, `/etc` и systemd);
- публичный IPv4/IPv6 и возможность открыть порты;
- `curl` и `tar` (есть в поддерживаемых дистрибутивах);
- 512 МБ RAM для панели; 1 ГБ+ рекомендуется, если mita работает на том же хосте.

## Установка одной командой

Рекомендуемый способ, работает из-под пользователя с sudo:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh | sudo bash
```

Без интерактивных вопросов, с параметрами:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh \
  | sudo bash -s -- --port 2096
```

Если вы уже root:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh)
```

Скрипт можно сначала скачать и прочитать:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh -o /tmp/noctra-install.sh
less /tmp/noctra-install.sh
sudo bash /tmp/noctra-install.sh
```

## Параметры

| Параметр | По умолчанию | Описание |
|---|---|---|
| `--port N` | `2096` (интерактивно) | порт панели; спрашивается при обычной установке |
| `--listen ADDR` | `0.0.0.0` | адрес прослушивания; `127.0.0.1` за reverse proxy |
| `--domain DOMAIN` | — | домен для сертификата / Let’s Encrypt |
| `--email EMAIL` | — | email аккаунта Let’s Encrypt (необязательно) |
| `--ip-cert` | спрашивается | доверенный короткоживущий Let’s Encrypt-сертификат для публичного IP |
| `--self-signed` | спрашивается | создать самоподписанный сертификат без вопроса |
| `--letsencrypt` | спрашивается | получить сертификат Let’s Encrypt для `--domain` |
| `--lang ru\|en` | спрашивается | язык установщика |
| `--no-tls` | выкл | работать только по HTTP |
| `--tls-cert PATH` / `--tls-key PATH` | — | отдавать панель по HTTPS напрямую |
| `--panel-url URL` | — | публичный базовый URL для ссылок подписок |
| `--version V` | `0.3.5` | версия панели для загрузки |
| `--ref REF` | `refs/heads/main` | git-ref (ветка, тег, коммит) для загрузки |
| `--repo OWNER/REPO` | `stbmrg/noctra-ui` | репозиторий загрузки (для форков) |
| `--binary PATH` | — | установить локальный бинарник без загрузки |
| `--dry-run` | выкл | скачать и проверить архив, затем выйти без установки |
| `--no-mita` | выкл | не устанавливать `mita` автоматически (для опытных) |
| `--mita-version V` | последняя | версия mita/mieru для установки |
| `--yes` | выкл | неинтерактивные значения по умолчанию (IP-сертификат, при неудаче self-signed) |
| `--no-start` | выкл | установить, но не запускать службу |
| `--force` | выкл | пропустить проверку версии ОС |

## Что делает установщик

1. Проверяет root, ОС, архитектуру и наличие `curl`/`tar`.
2. Скачивает архив релиза из **Release Assets** GitHub и проверяет SHA256.
3. Ставит `/usr/local/bin/noctra-ui` (0755).
4. Создаёт `/etc/noctra-ui` (0700) для БД, AES-ключа и первичных данных.
5. Автоматически ставит официальный пакет `mita`/mieru (если не указан `--no-mita`) и включает службу.
6. Создаёт доверенный короткоживущий Let’s Encrypt-сертификат для IP (через `acme.sh`, автопродление), сертификат для домена или самоподписанный, затем пишет `/etc/systemd/system/noctra-ui.service`.
7. Запускает панель по HTTPS и ждёт `/healthz` (первый вход — по `https://`).
8. Печатает URL и сгенерированные данные администратора.

Перед вопросами установщик предлагает выбрать язык: русский или English. Для IP-сертификата
нужен доступный извне порт 80; `acme.sh` ставит cron-задачу и сам продлевает сертификат.

При первом запуске панель генерирует случайный пароль администратора и сохраняет его в
`/etc/noctra-ui/initial_admin.txt` (0600). При повторных запусках файл не пересоздаётся.

## Сборка из исходников

Если не хотите запускать готовый бинарник, соберите панель самостоятельно:

```bash
git clone https://github.com/stbmrg/noctra-ui.git
cd noctra-ui
go test ./...
go build -trimpath -ldflags "-s -w -X github.com/stbmrg/noctra-ui/internal/config.Version=dev" \
  -o build/noctra-ui ./cmd/noctra-ui
```

Установщик можно использовать с локальным бинарником: `--binary build/noctra-ui`. Релизные архивы
собираются в GitHub Actions и лежат в Release Assets, а не в `dist/` репозитория.

## Первый вход

1. Откройте HTTPS-адрес, который напечатал установщик (для self-signed подтвердите предупреждение браузера).
2. Войдите с данными из вывода установщика или `initial_admin.txt`.
3. Смените пароль — панель требует это до перехода на другие страницы.
4. Язык (RU/EN) и тема переключаются в верхней панели и в **Настройках**.
5. На HTTPS панель можно установить как PWA: кнопка установки в верхней панели или меню браузера.

## Управление

На сервере доступна команда:

```bash
sudo noctra-ui
```

Она открывает меню:

1. проверка статуса службы;
2. остановка;
3. перезапуск;
4. запуск;
5. параметры доступа — URL, порт, версия, путь к данным и **актуальный** логин/пароль
   администратора;
6. сброс пароля администратора на новый случайный;
7. полное удаление Noctra UI с подтверждением.

Полное удаление стирает службу, бинарник и `/etc/noctra-ui`; пакет `mita` и его конфигурация
остаются нетронутыми.

## HTTPS-сертификат

При интерактивной установке скрипт спрашивает язык, порт панели и режим сертификата:

1. **Let’s Encrypt для IP** — доверенный короткоживущий сертификат для публичного IP; нужен
   доступный извне порт 80. `acme.sh` продлевает его автоматически (cron) и перезапускает панель.
   Это рекомендуемый режим для установки без домена; Hiddify принимает такой сертификат.
2. **Let’s Encrypt для домена** — нужен домен, указывающий на сервер, и свободный порт 80.
3. **Самоподписанный** — браузер покажет предупреждение; мобильные клиенты могут отказаться
   скачивать подписку.
4. **HTTP** — не рекомендуется.

Свои сертификаты можно передать через `--tls-cert` и `--tls-key`. Созданный сертификат лежит в
`/etc/noctra-ui/tls/`; для IP-сертификата `acme.sh` хранит конфигурацию автопродления и cron-задачу.

Самоподписанный сертификат подходит для входа в панель через браузер (после подтверждения
предупреждения), но мобильные клиенты, включая Hiddify 5.9+, не доверяют ему и могут не скачать
URL подписки. Для подписок используйте IP-сертификат Let’s Encrypt, домен с доверенным
сертификатом или прямую Hiddify-ссылку со страницы пользователя.

## mieru (mita)

Установщик сам ставит официальный пакет и включает `mita`. Прокси запускается после создания
первого пользователя. Для обновлений используйте **Диагностика → Обновить mieru**; панель также
раз в неделю проверяет новую версию. **Запуск / Остановка / Перезапуск / Reload** остаются в диагностике.

## Порты и firewall

| Порт | Назначение |
|---|---|
| `2096/tcp` | панель (ограничьте по IP/VPN или поставьте за HTTPS) |
| `42242/tcp` | mieru TCP (по умолчанию, можно изменить) |
| `20200-20210/udp` | диапазон mieru UDP (по умолчанию, можно изменить) |

UFW:

```bash
ufw allow 2096/tcp
ufw allow 42242/tcp
ufw allow 20200:20210/udp
ufw reload
```

В облаке откройте те же порты в security group. Панель не меняет firewall автоматически.

Проверка прослушивания:

```bash
ss -tlnp | grep -E '2096|42242'
ss -ulpn | grep 20200
```

## HTTPS

Прямой TLS:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh \
  | sudo bash -s -- --tls-cert /etc/ssl/panel.crt --tls-key /etc/ssl/panel.key \
      --panel-url https://panel.example.com
```

Reverse proxy (рекомендуется): слушайте loopback и завершайте TLS в Caddy/nginx.

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh \
  | sudo bash -s -- --listen 127.0.0.1 --panel-url https://panel.example.com
```

Пример Caddy:

```caddyfile
panel.example.com {
    reverse_proxy 127.0.0.1:2096
}
```

Caddy/nginx должны передавать `X-Forwarded-Proto: https` — панель использует его для secure-cookie.
Ссылки подписок берутся из `--panel-url`, поэтому указывайте публичный HTTPS-адрес.

## Сосуществование с Hiddify Manager

Если Hiddify Manager уже занимает `42242/tcp` под mieru, отключите mieru в Hiddify или выберите
другие порты в Noctra UI. Два независимых `mita` не могут слушать один порт.

## Обновление

На главной странице нажмите **«Проверить»** в плитке **«Версия панели»**. Если доступна новая
версия, нажмите **«Обновить»** — панель скачает Release Asset, проверит SHA256, заменит бинарник и
перезапустит службу; `/etc/noctra-ui` сохраняется.

Резервный способ — повторно запустить установщик:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh | sudo bash
```

mieru обновляется через **Диагностика → Обновить mieru** (по умолчанию последняя версия).

## Удаление

Одна команда — удаляет службу и бинарник, данные и mita сохраняются:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash
```

Полная очистка — вместе с данными панели и mita:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash -s -- --all
```

| Параметр | Действие |
|---|---|
| `--purge` | удалить `/etc/noctra-ui` (БД, ключ, учётные данные) |
| `--remove-mita` | удалить mita, `/etc/mita`, `/var/lib/mita` |
| `--all` | то же, что `--purge --remove-mita` |
| `--keep-data` | сохранить `/etc/noctra-ui` (по умолчанию) |

`--yes` принимается для автоматизации; скрипт ничего не спрашивает.

Полное руководство: [Удаление](uninstall.md).

## Проверка установки

```bash
systemctl status noctra-ui
journalctl -u noctra-ui -n 50 --no-pager
curl -fsS http://127.0.0.1:2096/healthz   # должно вывести: ok
mita version
```

Если панель не запускается, см. [Диагностику](troubleshooting.md#панель-не-запускается).

## Что дальше

- [Настроить транспорты, порты и пользователей](configuration.md)
- [Подключить клиентов](clients.md)
- [Подписки](subscriptions.md)

