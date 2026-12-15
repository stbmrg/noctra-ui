# Клиенты и ссылки

**Русский** · [English](../en/clients.md)

На странице каждого пользователя есть QR-коды, Hiddify-ссылка, URL подписки и альтернативные форматы.
Выбирайте формат под свой клиент.

## Минимальные версии клиентов

С mieru **3.41.0** user hint стал обязательным: клиенты **mieru ≤ 3.30.1** и **mihomo ≤ 1.19.23**
к обновлённому серверу не подключатся. Обновите клиент до mieru 3.31+ или mihomo 1.19.24+.
Панель больше не показывает переключатель user hint — он всегда включён.

## Форматы

| Формат | Где | Для чего |
|---|---|---|
| Hiddify-ссылка | страница пользователя / `/sub/<token>/links` | Hiddify «добавить из буфера» |
| `mierus://` simple | страница пользователя → подробности | официальный mieru, ручной импорт |
| `mieru://` standard | страница пользователя → подробности | официальный mieru (`base64` protobuf) |
| `client.json` | `/sub/<token>/json` | конфиг официального клиента mieru |
| sing-box JSON | `/sub/<token>/hiddify` | подписка **Hiddify** |
| mihomo YAML | `/sub/<token>/clash` | Karing, ClashMi, Clash Verge Rev, Shadowrocket, ClashMetaForAndroid, husi |
| URL подписки | `/sub/<token>` | браузеры; Hiddify/Clash user agent перенаправляется на `/hiddify` или `/clash` |

Hiddify-ссылка повторяет формат Hiddify Manager:

```
mieru://USER:PASSWORD@HOST/?handshake-mode=HANDSHAKE_NO_WAIT&mtu=1400&multiplexing=MULTIPLEXING_HIGH&port=42242&protocol=TCP&port=20200-20210&protocol=UDP#NAME
```

Для Hiddify ≤ 5.5.5 укажите **IP** в **Настройки → Публичный адрес**: эти версии не резолвят домен
внутри mieru-профиля.

## Hiddify

1. Добавьте URL подписки со страницы пользователя (`/sub/<token>/hiddify`) или скопируйте
   Hiddify-ссылку и используйте **Профили → Добавить профиль → Из буфера обмена**.
2. Обновите профиль — появятся два mieru outbound: `<user> · mieru TCP` и `<user> · mieru UDP`.
3. Подключитесь и проверьте задержку/health.

Если панель работает по HTTPS с самоподписанным сертификатом (например, IP-сертификат Let’s Encrypt
не выпустился), Hiddify 5.9+ может отклонить URL подписки с `ERROR TLS_CERT`. В этом случае
используйте **Hiddify-ссылку** (импорт из буфера), переустановите панель с `--ip-cert` или настройте
доверенный сертификат для домена. Подробнее — в
[troubleshooting](troubleshooting.md#hiddify-error-tls_cert--сертификат-сервера-не-заслуживает-доверия).

Hiddify получает sing-box JSON:

```json
{
  "type": "mieru",
  "tag": "user · mieru",
  "server": "203.0.113.10",
  "server_port": 0,
  "username": "user",
  "password": "secret",
  "multiplexing": "MULTIPLEXING_HIGH",
  "handshake_mode": "HANDSHAKE_NO_WAIT",
  "portBindings": [
    {"protocol": "TCP", "port": 42242, "portRange": ""},
    {"protocol": "UDP", "port": 0, "portRange": "20200-20210"}
  ]
}
```

## Клиенты семейства Clash

Используйте `/sub/<token>/clash` как подписку (Karing, ClashMi, Clash Verge Rev, ClashMetaForAndroid,
Shadowrocket, husi) или импортируйте YAML вручную. Панель создаёт отдельный proxy на каждый port
binding:

```yaml
proxies:
  - name: "phone · mieru · TCP 42242"
    type: mieru
    server: "203.0.113.10"
    port: 42242
    transport: TCP
    udp: true
    username: "user"
    password: "secret"
    multiplexing: MULTIPLEXING_HIGH
    handshake-mode: HANDSHAKE_NO_WAIT
```

Для диапазона используется `port-range: "20200-20210"` и `transport: UDP`. В одной записи нельзя
совмещать `port` и `port-range`, поэтому записей несколько.

## Официальный клиент mieru

- Стандартная ссылка: `mieru import config "mieru://..."` (base64 protobuf).
- Simple-ссылка: `mieru import config "mierus://..."`; в ней нет `socks5Port`, поэтому на новом
  устройстве порты может потребоваться задать вручную.
- `client.json`: скачайте и примените `mieru apply config client.json`, затем `mieru start`.

Проверить ссылку без импорта:

```bash
mieru explain config "mieru://..."
```

## AWG Manager на Keenetic (Entware)

[AWG Manager](https://github.com/hoaxisr/awg-manager) поддерживает mieru через sing-box:
импорт `mieru://`/`mierus://`, Clash YAML, sing-box JSON и канонического `client.json`
(формат `mieru apply config`), в том числе **URL-подписки с автообновлением**. Traffic pattern,
включая low entropy, сохраняется при импорте.

1. Возьмите ссылку подписки:
   - один сервер — `https://panel/sub/ТОКЕН/json` (лучший вариант для TSPU: pattern сохраняется);
   - несколько серверов/нод — `https://panel/sub/ТОКЕН/clash` (failover-группы, pattern сохраняется)
     или `/hiddify` (без pattern);
   - только UDP — `https://panel/sub/ТОКЕН/json?transport=udp`.
2. AWG Manager → Sing-box → Подписки → Добавить по URL; выберите автообновление (6/12/24 ч).
   Для вставки вручную автообновления нет — список замораживается.
3. Включите на сервере пресет **TSPU (16 КБ)**; при обновлении подписки AWG Manager получит
   traffic pattern и будет фрагментировать/снижать энтропию на клиенте.
4. Проверьте оба outbound'а TCP и UDP; при обрыве TCP переключитесь на UDP-подписку.

Требования: свежий AWG Manager с поддержкой mieru JSON (issue #449) и mieru 3.35+
(для low entropy; с mieru 3.41.0 user hint обязателен). Ограничения: `/json` импортирует активный профиль (один сервер); для
нескольких серверов используйте Clash YAML. Hiddify/sing-box JSON не переносит traffic pattern.

## QR-код

На странице пользователя есть два QR-кода:

- **QR — подписка Hiddify** кодирует URL `/sub/<token>/hiddify`;
- **QR — прямая ссылка** кодирует `mieru://...` для официального клиента mieru.

Сканируйте нужный QR в клиенте или копируйте URL подписки для десктопных клиентов. QR генерируется
локально панелью, внешние сервисы не используются.

## Выбор транспорта

- **TCP + UDP включены** — рекомендуемый вариант: TCP быстрее, UDP выживает при «заморозке» TCP
  в отдельных сетях.
- Несколько портов на транспорт повышают устойчивость — клиент выбирает случайный.
- Если транспорт выключен, его порты исчезают из конфигураций клиентов после обновления подписки.
- MTU, multiplexing и handshake — клиентские значения по умолчанию из **Настроек**; они должны быть
  совместимы с сервером (MTU 1280–1400).

## Проверка подключения

- Hiddify/Karing: тест задержки и статус «подключено».
- Официальный mieru: `mieru test`, `mieru get metrics` (`CurrEstablished > 0`,
  `FailedDirectDecrypt = 0`).
- Сервер: страница **Сессии**, `mita get connections`, **Диагностика → метрики** или
  **Диагностика → Проверки** (ping/TCP-порт/traceroute с сервера).

Если клиент подключается, но страницы не грузятся, проверьте DNS/MTU и правила на странице
**Подключения**.

## Частые проблемы импорта

| Симптом | Решение |
|---|---|
| Hiddify пишет «профиль не поддерживается» | обновите Hiddify; поддержка mieru зависит от версии |
| Hiddify не подключается по домену | укажите IP в **Настройки → Публичный адрес** (≤ 5.5.5) |
| Clash-клиент не видит прокси | используйте `/clash`, а не `/hiddify` |
| Подписка 403 | пользователь отключён или истёк; проверьте его страницу |
| Подписка 404 | токен перевыпущен; скопируйте новый URL |
| QR не сканируется | увеличьте страницу или скопируйте ссылку вручную |

Подробнее: [Диагностика](troubleshooting.md).
