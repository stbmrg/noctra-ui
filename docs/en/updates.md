# Updates and channels

The panel can check for updates, display release notes and install updates on a schedule.

## Channels

Open the separate **Updates** section and choose:

- **Stable** — GitHub Releases from the public `main` repository;
- **Beta** — a rolling prerelease built from the `dev` branch.

The beta build is rebuilt on every push to `dev` and published as a prerelease. It may be unstable; use
the stable channel for production. The `stbmrg/noctra-ui-dev` repository must be public for the beta
channel to work (otherwise the GitHub API returns `404`).

The panel refreshes update information automatically when the dashboard is opened (at most once
every 15 minutes). If something is available, the dashboard version card shows a glowing link to
**Updates**. **What's new**
shows the latest release or beta build notes.

**Check** opens a dialog: if an update is available, it offers to install it or close the dialog; if
the panel is current, it simply reports that no update is available. The panel version tile glows
while an update is available. Green success notices disappear after 10 seconds.

## Automatic updates

Settings and schedules are available in the **Updates** section.

- Separate schedules for the panel and mita: off, daily, weekly.
- The run time is server local time.
- A pre-update backup is created before panel auto-update. If the backup password is missing or the
  copy fails, auto-update is skipped.
- After installing the panel, `/healthz` is checked; on failure the previous binary is restored and the
  service is restarted automatically.
- mita is updated from the official package and the panel configuration is applied afterwards.

## Manual update

Open **Updates** from the dashboard or the sidebar:

1. **Check** — refresh the panel and mieru release information.
2. **Update** — open the panel update dialog or update mieru from its card. The panel dialog shows the current version, the available version (for beta, also the build commit), the channel and a link to **What's new**. In the mieru card, **What's new** opens the mieru releases page on GitHub. The mieru update dialog offers a list of stable releases; the install button is enabled only when the selected version differs from the installed one, so you can both update and roll back.
3. Confirm the update: the panel downloads the archive, verifies SHA256, installs it and shows live progress while the service restarts.
4. After `/healthz` passes, the dialog reports success and reloads the page. A failure or timeout is shown without hiding the panel.

A pre-update copy is also created for manual updates when **Pre-update backup** is enabled; if it
fails, the update continues with a warning.

## Rollback

If the health check fails after an automatic panel update, `/usr/local/bin/noctra-ui.bak` is restored
automatically. For a manual rollback, restore that file and restart the service.

## Limitations

- GitHub API rate limits may temporarily prevent checks.
- The beta channel depends on GitHub Actions in the dev repository.
- mita auto-update has no automatic package rollback; use the package manager if needed.
