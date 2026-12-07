# Telegram bot

The bot has two roles and is disabled by default:

1. **Admin notifications** — panel and mita updates, backup failures, node statuses
   (offline/degraded/online again), network auto-rollback, expired users.
2. **User self-service** — with `/start <code>` a user receives their own links and usage.
   The bot knows nothing about other users.

## Setup

1. Create a bot at [@BotFather](https://t.me/BotFather): `/newbot`, copy the token.
2. Find your `chat_id`: message the bot and open
   `https://api.telegram.org/bot<TOKEN>/getUpdates` (`message.chat.id`), or use
   [@userinfobot](https://t.me/userinfobot).
3. Panel → **Settings → Telegram**: enable the bot, paste the token and `chat_id`
   (separate multiple values with commas; group IDs are negative).
4. Press **Send a test message**.
5. If the server cannot reach `api.telegram.org`, set an HTTP/HTTPS proxy.

## Notifications

Events are toggled per checkbox. Duplicates are suppressed by cooldowns:
panel/mita updates — every 12 hours, node statuses — every 15 minutes, backup failures — hourly.

## Users

The subscription code is the last part of the personal link: `https://panel.example.com/sub/CODE`.
The user opens the bot and sends `/start CODE` (or `/link CODE`). The reply contains:

- Hiddify / Clash / client.json links and the page with QR codes;
- traffic for the last day and 30 days, the limit and the expiry date.

Commands: `/start`, `/link`, `/help`. The bot answers only for a valid code: other codes are never
revealed and there is no user list.

## Security

- The bot token is stored encrypted in `panel.db` and never shown after saving.
- A subscription code grants access to links — do not share it.
- User passwords and private keys are never available to the bot.
- The panel base URL (`panel_base_url`) must be set, otherwise the bot asks to configure it.

## Limitations

- No admin commands via the bot: all management stays in the panel (by design).
- Telegram sees message metadata — outside the panel's control.
- The bot sends text links, not QR images; the QR page is available via a link.
