# Backups

Noctra UI can create encrypted backups of users, settings and connection configuration. Backups can
be kept on the server or downloaded in the browser.

## What is included

- `panel.db` — users, client passwords (encrypted), subscription tokens, quotas, panel settings,
  server configuration and outbounds;
- `secret.key` — required to decrypt client passwords and the admin password;
- `manifest.json` — app version, date, contents and database SHA256.

**Not included:** TLS certificates and private keys, admin sessions, audit log, traffic history,
`initial_admin.txt`. `panel.db` does contain user tags, mita configuration history, update channel
settings and the monitoring token. This is intentional: when moving to a new IP the old certificate must not
overwrite the new one, and traffic/audit history should not be mixed into configuration backups.

Every archive is encrypted with a password (AES-256-GCM, scrypt-derived key). The password is never
stored in plaintext. Old archives require the old password.

## Manual backup

Open **Backups** in the sidebar. In **Manual backup**, choose:

- **Keep on server** — the file appears in the list;
- **Download in browser** — the file is downloaded and is not kept on the server.

Set the **Backup password** in the adjacent card before the first backup. The same password is used
to create and restore archives.

Server-side files are stored in `/var/backups/noctra-ui/` with `0700` permissions.

## Schedule

In **Scheduled backups**, choose:

- off;
- daily;
- every 3 days (72 hours);
- weekly;
- monthly.

Runs start after **04:00 server time**. The last **3 automatic copies** are kept; older copies are
removed automatically. Manual copies are never removed automatically.

Scheduled backups use the configured backup password.

## Pre-update backup

**Before update** is enabled by default. A separate copy is created before updating the panel; the
last 3 copies are kept. If a copy cannot be created (for example, no password is set), the update is
not blocked — a warning is written to the audit log and backup status.

## Restore in the browser

1. Open **Backups → Restore**.
2. Choose a `.ncbak` archive.
3. Enter the archive password.
4. Keep **Use the current panel URL** checked when restoring to a new server or IP.
5. Confirm. The panel restarts.

During restore:

- users, passwords, tokens and settings are replaced by the archive;
- current TLS certificates are **not** changed;
- current sessions are signed out;
- current traffic history and audit are cleared (they are not part of the archive);
- `panel_base_url` and `public_host` are updated to the current address when requested;
- the `mita` configuration is applied automatically after restart.

## Moving to another server over SSH

1. Install Noctra UI on the new server; the installer creates a new certificate.
2. Copy the archive:
   ```bash
   scp noctra-backup-....ncbak root@NEW_IP:/root/
   ```
3. On the new server open:
   ```bash
   sudo noctra-ui
   ```
4. Choose **Backups → Restore from file**, enter the path, password and new panel URL.
5. Verify users and subscriptions.

For an IP certificate, the new IP gets its own certificate. For a domain, update DNS and reissue the
certificate if needed.

## CLI

`sudo noctra-ui` has a **Backups** section:

- create a server-side copy;
- list files and paths for `scp`;
- restore from a file;
- delete;
- schedule;
- enable/disable the pre-update backup.

The **Reinstall panel** item in the main CLI menu also creates a pre-update backup first. If the
panel already stores a backup password, it is used; otherwise the CLI asks for one and saves it for
future backups. After a successful backup the binary is reinstalled and the service restarted.

The CLI **Update** item also creates a pre-update backup first and prints the full server path to
the archive after updating the panel, mieru or both components.

## Limitations

- Browser SSH vault data is local to the browser and is not included.
- Traffic history and audit are intentionally excluded.
- An IP certificate requires port 80 to be reachable for reissue/renewal after moving.
- Keep the archive password separately; restore is impossible without it.
