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
  | sudo bash -s -- --port 2096 --with-mita
```

Если вы уже root:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh)
```

Скрипт можно сначала скачать и прочитать:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh -o /tmp/noctra-install.sh
less /tmp/noctra-install.sh
sudo bash /tmp/noctra-install.sh --with-mita
```

## Параметры

| Параметр | По умолчанию | Описание |
|---|---|---|
| `--port N` | `2096` | порт панели |
| `--listen ADDR` | `0.0.0.0` | адрес прослушивания; `127.0.0.1` за reverse proxy |
| `--tls-cert PATH` / `--tls-key PATH` | — | отдавать панель по HTTPS напрямую |
| `--panel-url URL` | — | публичный базовый URL для ссылок подписок |
| `--version V` | `0.1.2` | версия панели для загрузки |
| `--ref REF` | `refs/heads/main` | git-ref (ветка, тег, коммит) для загрузки |
| `--repo OWNER/REPO` | `stbmrg/noctra-ui` | репозиторий загрузки (для форков) |
| `--binary PATH` | — | установить локальный бинарник без загрузки |
| `--dry-run` | выкл | скачать и проверить архив, затем выйти без установки |
| `--with-mita` | выкл | установить официальный пакет `mita` |
| `--mita-version V` | последняя | версия mita для `--with-mita` |
| `--no-start` | выкл | установить, но не запускать службу |
| `--force` | выкл | пропустить проверку версии ОС |

## Что делает установщик

1. Проверяет root, ОС, архитектуру и наличие `curl`/`tar`.
2. Скачивает `dist/v<версия>/noctra-ui-linux-<arch>.tar.gz` с GitHub и проверяет SHA256.
3. Ставит `/usr/local/bin/noctra-ui` (0755).
4. Создаёт `/etc/noctra-ui` (0700) для БД, AES-ключа и первичных данных.
5. С `--with-mita`: устанавливает официальный `.deb`/`.rpm` и включает `mita`.
6. Пишет `/etc/systemd/system/noctra-ui.service`, включает и запускает службу.
7. Ждёт `/healthz`, печатает URL и сгенерированные данные администратора.

При первом запуске панель генерирует случайный пароль администратора и сохраняет его в
`/etc/noctra-ui/initial_admin.txt` (0600). При повторных запусках файл не пересоздаётся.

## Первый вход

1. Откройте `http://IP_СЕРВЕРА:2096` (или ваш HTTPS-адрес).
2. Войдите с данными из вывода установщика или `initial_admin.txt`.
3. Смените пароль — панель требует это до перехода на другие страницы.
4. Язык (RU/EN) и тема переключаются в верхней панели и в **Настройках**.

## Установка mita

**Вариант A — при установке:** добавьте `--with-mita`.

**Вариант B — из панели:** **Диагностика → Установить mita**. Панель скачает официальный пакет,
установит его, включит службу и покажет лог. Это рекомендуемый способ обновления.

**Вариант C — вручную:**

```bash
curl -fSsLO https://raw.githubusercontent.com/enfein/mieru/refs/heads/main/tools/setup.py
sudo python3 setup.py
```

После установки mita откройте **Сервер** и нажмите **Сохранить и применить**, чтобы записать
конфигурацию панели и запустить прокси.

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

Повторно запустите установщик — он заменит бинарник и systemd-службу, сохранит `/etc/noctra-ui`
и перезапустит панель:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh | sudo bash
```

mita обновляется через **Диагностика → Установить mita** (по умолчанию последняя версия).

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

