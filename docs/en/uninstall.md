# Uninstall

[Русский](../ru/uninstall.md) · **English**

Noctra UI is removed with one command. By default the service and binary are deleted, while
`/etc/noctra-ui` and mita are kept. Use `--all` for a complete cleanup.

## One command

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash
```

## Full cleanup

Removes the panel, its data and mita:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/uninstall.sh | sudo bash -s -- --all
```

## Options

| Option | Effect |
|---|---|
| `--purge` | delete `/etc/noctra-ui` (database, secret key, credentials) |
| `--remove-mita` | remove mita, `/etc/mita`, `/var/lib/mita`, `/var/run/mita`, the `mita` user/group |
| `--all` | same as `--purge --remove-mita` |
| `--keep-data` | keep `/etc/noctra-ui` (default) |
| `--yes` | accepted for automation; the script never prompts |

## What is removed

| Component | Default | With `--all` |
|---|---|---|
| `noctra-ui` service and unit | yes | yes |
| `/usr/local/bin/noctra-ui` | yes | yes |
| `/etc/noctra-ui` (DB, key, credentials) | kept | yes |
| mita package and config | kept | yes |
| mita user, group and socket dir | kept | yes |

The script is idempotent: it can be run when Noctra UI is not installed.

## Before deleting data

Back up the panel database and the AES key — without the key client passwords cannot be decrypted:

```bash
tar czf /root/noctra-backup-$(date +%F).tgz /etc/noctra-ui
```

Also export the effective mita configuration if you need it for migration:

```bash
mita describe config > /root/mita-config-$(date +%F).json
```

## Verify

```bash
systemctl is-active noctra-ui mita      # inactive / unknown
ls /usr/local/bin/noctra-ui             # No such file
ls /etc/noctra-ui                       # No such file (with --all)
ss -tlnp | grep 2096                    # nothing
```

## Manual removal

If the script cannot be downloaded:

```bash
sudo systemctl stop noctra-ui
sudo systemctl disable noctra-ui
sudo rm -f /etc/systemd/system/noctra-ui.service
sudo systemctl daemon-reload
sudo rm -f /usr/local/bin/noctra-ui
sudo rm -rf /etc/noctra-ui            # only if the data is no longer needed
```

To remove mita manually, use the official package manager (`apt purge mita` or `rpm -e mita`) and
delete `/etc/mita`, `/var/lib/mita`, `/var/run/mita`.

## Reinstall

After removal, install again with the one-command installer:

```bash
curl -fsSL https://raw.githubusercontent.com/stbmrg/noctra-ui/refs/heads/main/install.sh | sudo bash -s -- --with-mita
```

See [Installation](installation.md) for details.
