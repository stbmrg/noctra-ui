# Users: bulk operations

The **Users** page supports search, tag filtering, bulk actions, import and export.

## Bulk actions

Select users with checkboxes and choose:

- enable;
- disable;
- extend expiry by N days;
- set quota in GB;
- add tag;
- remove tag;
- delete users.

The result count is shown after the action, and the mita configuration is applied once.

## Tags

A tag is a free-form label separated by commas, for example `family, work`. Tags are shown in the
table, included in search and available in the filter.

## Export

**Export** downloads CSV or JSON. Passwords are excluded by default. For migration, enable
**Include passwords** and confirm; the file contains plaintext passwords, so keep it secure.

Fields: `username`, `password`, `enabled`, `note`, `tags`, `quota_days`, `quota_gb`,
`allow_private`, `allow_loopback`, `expires_at`, `sub_token`.

## Import

**Import** accepts CSV or JSON. Users are matched by `username`:

- a new user is created and requires a password;
- an existing user is updated; an empty password keeps the current one;
- invalid rows are skipped.

The mita configuration is applied once after import. Client passwords are encrypted with AES-256-GCM.

## Backups

Tags, imported users and settings live in `panel.db` and are included in backups. Bulk actions are
recorded in the audit log.
