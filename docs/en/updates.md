# Updates

Noctra UI checks for panel and mieru updates, shows release notes and installs selected versions.
Everything is managed from the **Updates** section in the sidebar.

## Updates section

The page contains two cards and an automatic-update settings block.

**Noctra UI panel**

- installed and available versions, plus status ("No updates available" or "Update available");
- **Check for updates** opens the check dialog;
- **What's new** shows the latest release or beta build notes;
- **Update** appears only when a new version is available.

**mieru**

- installed and available versions, plus status;
- **Check for updates** opens the check and version selection dialog;
- **What's new** opens the [mieru releases page](https://github.com/enfein/mieru/releases) on GitHub;
- **Update** appears only when a new version is available.

mieru uses stable releases only. In the check dialog you can select the latest version, the installed
version or an older stable version. The install button stays disabled while the selection matches the
installed version, so the current version cannot be reinstalled by accident. For an older version the
button changes to **Install mieru**, which is the supported rollback path.

## Dashboard and automatic checks

The dashboard version card shows a short panel version without the commit, for example `1.2.0`.
When signing in, the panel checks for panel and mieru updates automatically, at most once every
15 minutes. If either component has an update, the card shows a glowing **Update available** link to
the Updates section. Otherwise it shows a **Check for updates** link. The dashboard never installs an
update directly; it always opens the Updates section first.

## Panel channels

The panel channel is selected in the automatic-update block at the bottom of the page:

- **Stable** — GitHub Releases from the public `main` repository;
- **Beta** — a rolling prerelease built from the `dev` branch.

The beta build is rebuilt on every push to `dev` and may be unstable; use stable for production. The
`stbmrg/noctra-ui-dev` repository must be public for the beta channel, otherwise the GitHub API returns
`404`. The channel applies to the panel only; mieru is always stable.

## Automatic updates

Settings are at the bottom of the **Updates** section.

- separate schedules for the panel and mieru: off, daily, weekly;
- the run time uses the server clock;
- a pre-update backup is created before panel auto-update; if the backup password is missing or the
  copy fails, auto-update is skipped;
- after installing the panel, `/healthz` is checked; on failure the previous binary is restored and the
  service is restarted automatically;
- mieru is updated from the official stable package and the panel configuration is applied afterwards.

## Cascades and updates

When a cascade is active, a mieru update requires explicit confirmation in the update dialog: the
panel warns that active cascade connections may drop and lists the cascade names. The update cannot
start without that acknowledgement.

- **Panel and mieru auto-update is paused** while a cascade is active because a background job cannot
  show the required acknowledgement. Once the cascade is disabled, auto-update resumes on schedule.
- **Order:** update the exit servers B first and verify they are reachable, then update the entry
  server A. If this server is used as an exit by other Noctra panels, its mieru update drops their
  connections too — notify the entry-server owners.
- **Do not disable the cascade “for the update”** if you want to keep fail-closed behaviour: without
  the cascade, traffic may go direct. For a full maintenance stop, stop mita instead of disabling the
  cascade.
- A panel update restarts only the panel; mita and the cascade connector keep running. A mieru update
  restarts mita and drops active connections.

## Manual update

### Panel

1. Click **Check for updates** in the panel card.
2. If a version is available, click **Update** and confirm the installation.
3. The panel downloads the archive, verifies SHA256, creates a pre-update backup, installs the binary
   and shows live progress while the service restarts.
4. After `/healthz` passes, the dialog reports success and reloads the page. A failure or timeout is
   shown in the dialog without taking the panel offline.

**What's new** in the card opens the latest release notes. On the beta channel the dialog also shows
the build commit.

### mieru

1. Click **Check for updates** in the mieru card to open the check dialog.
2. Select a version from the stable releases list. The installed version is marked, and the install
   button is enabled only for a different version.
3. Click **Update mieru** for a newer version or **Install mieru** for a rollback.
4. Wait for the job to finish and for the panel configuration to be applied.
5. If the new version does not start or does not answer `mita status`, the panel automatically
   reinstalls the previous package version and verifies it; the error reports the rollback result.

Manual mieru updates are no longer in Diagnostics; Diagnostics now contains only health checks and
service controls.

## Rollback

- **Panel:** if the health check fails after an automatic update, `/usr/local/bin/noctra-ui.bak` is
  restored automatically. For a manual rollback, restore that file and restart the service.
- **mieru:** if the service fails to start or does not answer `mita status` after the update, the
  panel automatically rolls back to the previous package version and verifies it again; if the
  rollback fails, the error contains both reasons. Manually, you can pick any stable version in the
  mieru check dialog or use the package manager.

## Updating from the CLI

`sudo noctra-ui` → **10) Update** can update the panel, mieru-proxy or both components to the latest
version. The panel uses the selected **Stable** or **Beta** channel; mieru is always updated from
Stable. A pre-update backup is created first: the CLI uses the password already configured in the
panel, or asks for and saves a new one. After the operation it prints the server path to the archive.

In the channel menu **3) Back** returns to the update menu and **0) Exit** quits the CLI.

## Limitations

- GitHub API rate limits (60 unauthenticated requests per hour per IP) may temporarily prevent checks.
  Behind a shared NAT or after the limit is exhausted, set `NOCTRA_GITHUB_TOKEN` in the `noctra-ui`
  service environment — a GitHub token with no scopes raises the limit and avoids false failures.
- The beta channel depends on GitHub Actions in the dev repository.
- The mieru version list is limited to the latest stable GitHub releases.
