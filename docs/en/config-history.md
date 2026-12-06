# Configuration history

Before every **Server** or **Connections** save, the panel stores the previous and new mita configuration.
Open **Configuration history** from the Server page.

## Stored data

- date and actor;
- action (`server_update`, `outbounds_update`, `rollback`);
- previous and new JSON configuration;
- short summary (ports, egress);
- the last 30 versions.

History is kept in the `config_versions` table in `panel.db` and is **included in backups**. Restoring a
backup restores history too.

## Diff view

Open a history entry to see a line diff: removed lines in red, added lines in green.

## Rollback

**Roll back to this version** writes the selected configuration to `server_config`, applies it to mita
and creates a new history entry with the `rollback` action. The current configuration is saved as the
previous snapshot, so a rollback can be undone.

If applying the configuration fails, the panel reports an error; check **Diagnostics**.
