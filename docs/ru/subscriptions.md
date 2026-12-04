# Подписки

**Русский** · [English](../en/subscriptions.md)

У каждого пользователя есть секретный токен подписки. Панель отдаёт одну и ту же конфигурацию в
нескольких форматах, чтобы Hiddify, клиенты семейства Clash и официальный mieru могли использовать
один URL.

## Эндпоинты

| URL | Content type | Назначение |
|---|---|---|
| `/sub/<token>` | HTML | страница подписки с двумя QR; известные клиенты перенаправляются на `/hiddify` или `/clash` |
| `/sub/<token>/hiddify` | `application/json` | sing-box JSON с mieru outbound (Hiddify) |
| `/sub/<token>/clash` | `text/yaml` | mihomo / Clash Meta YAML (`type: mieru`) |
| `/sub/<token>/json` | `application/json` | `client.json` официального mieru |
| `/sub/<token>/links` | `text/plain` | Hiddify-ссылка и `mierus://`, по одной в строке |

Базовый URL берётся из **Настройки → Базовый URL панели** (или `--panel-url` при установке).
Если он пуст, панель использует текущий хост запроса.

## Заголовки

Каждый ответ подписки содержит:

```
Subscription-Userinfo: upload=0; download=123456789; total=10737418240; expire=1798761600
Profile-Title: alice · mieru
Profile-Update-Interval: 6
```

- `download` — трафик за последние 30 дней (счётчик mita);
- `total` — лимит квоты в байтах, `0` — без ограничений;
- `expire` — Unix-время конца срока действия, `0` — бессрочно;
- `Profile-Update-Interval` — рекомендуемый интервал обновления в часах.

По этим заголовкам клиенты показывают остаток трафика и дней.

## Коды ответов

| Код | Значение |
|---|---|
| `200` | подписка отдана |
| `403` | пользователь отключён или истёк (в тексте указано, что именно) |
| `404` | токен не существует или перевыпущен |

## Перевыпуск токена

Страница пользователя → **Токен подписки → Перевыпустить**. Старый URL сразу перестаёт работать;
обновите URL в клиенте. Перевыпускайте, если ссылка случайно попала не туда.

## Примеры

```bash
# Hiddify / sing-box
curl -fsS https://panel.example.com/sub/TOKEN/hiddify | jq '.outbounds[] | select(.type=="mieru")'

# Clash / mihomo
curl -fsS https://panel.example.com/sub/TOKEN/clash

# Конфиг официального mieru
curl -fsS https://panel.example.com/sub/TOKEN/json -o client.json
```

## Как клиенты выбирают формат

- Hiddify — `/hiddify` (или Hiddify-ссылка / QR).
- Karing, ClashMi, Clash Verge Rev, Shadowrocket, ClashMetaForAndroid, husi — `/clash`.
- Официальный mieru — `mieru://`, `mierus://` или `/json`.

Некоторые клиенты определяют формат по URL; если ваш не умеет — используйте явный эндпоинт.
`/sub/<token>` — HTML-страница для человека. Если User-Agent похож на Hiddify/sing-box или
Clash-клиент, панель перенаправляет на `/hiddify` или `/clash`. Надёжнее использовать явные
эндпоинты: определение по User-Agent работает по возможности, а не гарантированно.

## Безопасность

Токен — bearer-секрет: любой, кто знает URL, может скачать конфигурацию пользователя.
- Не публикуйте ссылки подписок.
- Используйте HTTPS (`--panel-url https://...`).
- Перевыпускайте токены при потере устройства.
- Отключение или истечение срока даёт `403`, но не удаляет токен.

## Связанные разделы

- [Клиенты и ссылки](clients.md)
- [Сервер и пользователи](configuration.md)
- [Диагностика](troubleshooting.md)
