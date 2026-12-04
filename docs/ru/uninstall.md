# Удаление

**Русский** · [English](../en/uninstall.md)

Noctra UI удаляется одной командой. По умолчанию удаляются служба и бинарник, а `/etc/noctra-ui`
и mita сохраняются. Для полной очистки используйте `--all`.

## Одна команда

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash
```

## Полная очистка

Удаляет панель, её данные и mita:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash -s -- --all
```

## Параметры

| Параметр | Действие |
|---|---|
| `--purge` | удалить `/etc/noctra-ui` (БД, ключ, учётные данные) |
| `--remove-mita` | удалить mita, `/etc/mita`, `/var/lib/mita`, `/var/run/mita`, пользователя/группу `mita` |
| `--all` | то же, что `--purge --remove-mita` |
| `--keep-data` | сохранить `/etc/noctra-ui` (по умолчанию) |
| `--yes` | принимается для автоматизации; скрипт ничего не спрашивает |

## Что удаляется

| Компонент | По умолчанию | С `--all` |
|---|---|---|
| служба и unit `noctra-ui` | да | да |
| `/usr/local/bin/noctra-ui` | да | да |
| `/etc/noctra-ui` (БД, ключ, данные) | сохраняется | да |
| пакет и конфиг mita | сохраняется | да |
| пользователь, группа и socket-каталог mita | сохраняются | да |

Скрипт идемпотентен: его можно запускать, даже если Noctra UI не установлена.

## Перед удалением данных

Сделайте бэкап БД панели и AES-ключа — без ключа пароли клиентов не расшифровать:

```bash
tar czf /root/noctra-backup-$(date +%F).tgz /etc/noctra-ui
```

При необходимости сохраните действующий конфиг mita:

```bash
mita describe config > /root/mita-config-$(date +%F).json
```

## Проверка

```bash
systemctl is-active noctra-ui mita      # inactive / unknown
ls /usr/local/bin/noctra-ui             # No such file
ls /etc/noctra-ui                       # No such file (с --all)
ss -tlnp | grep 2096                    # пусто
```

## Ручное удаление

Если скрипт скачать нельзя:

```bash
sudo systemctl stop noctra-ui
sudo systemctl disable noctra-ui
sudo rm -f /etc/systemd/system/noctra-ui.service
sudo systemctl daemon-reload
sudo rm -f /usr/local/bin/noctra-ui
sudo rm -rf /etc/noctra-ui            # только если данные больше не нужны
```

Для удаления mita используйте штатный пакетный менеджер (`apt purge mita` или `rpm -e mita`) и
удалите `/etc/mita`, `/var/lib/mita`, `/var/run/mita`.

## Переустановка

После удаления панель можно поставить заново одной командой:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh | sudo bash -s -- --with-mita
```

Подробности — в [Установке](installation.md).
