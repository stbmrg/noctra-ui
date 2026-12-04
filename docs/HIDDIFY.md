# Совместимость с Hiddify и другими клиентами

## Что генерирует панель

Для каждого пользователя:

| Формат | URL | Содержимое |
|---|---|---|
| Hiddify / sing-box | `/sub/<token>/hiddify` | JSON с outbound `"type":"mieru"` |
| mihomo / Clash Meta | `/sub/<token>/clash` | YAML, `type: mieru`, `transport: TCP/UDP` |
| Официальный mieru | `/sub/<token>/json` | `client.json` |
| Ссылки | `/sub/<token>/links` | `mieru://` (Hiddify) + `mierus://` (simple) |
| Страница | `/sub/<token>` | HTML с QR и кнопками |

## Ссылка Hiddify

Формат повторяет Hiddify Manager (`hiddifypanel/hutils/proxy/xray.py`):

```
mieru://USER:PASSWORD@HOST/?handshake-mode=HANDSHAKE_NO_WAIT&mtu=1400&multiplexing=MULTIPLEXING_HIGH&port=42242&protocol=TCP&port=20200-20210&protocol=UDP#NAME
```

Особенности:

- в качестве `HOST` используйте **IP**: Hiddify ≤ 5.5.5 не резолвит домен в mieru-профиле;
- параметры `port`/`protocol` повторяются парами;
- `handshake-mode`, `multiplexing` и `mtu` должны совпадать с намерениями клиента (панель берёт значения
  из настроек панели и конфигурации сервера).

## sing-box JSON

Hiddify Manager (`hiddifypanel/hutils/proxy/singbox.py`) формирует outbound:

```json
{
  "type": "mieru",
  "tag": "user · mieru",
  "server": "203.0.113.10",
  "server_port": 0,
  "username": "user",
  "password": "password",
  "multiplexing": "MULTIPLEXING_HIGH",
  "handshake_mode": "HANDSHAKE_NO_WAIT",
  "portBindings": [
    {"protocol": "TCP", "port": 42242, "portRange": ""},
    {"protocol": "UDP", "port": 0, "portRange": "20200-20210"}
  ]
}
```

Панель генерирует такой outbound вместе с `selector`/`urltest`, DNS, TUN/mixed inbound и маршрутом.

## mihomo / Clash Meta

Одна запись прокси на каждый `portBinding` (нельзя одновременно `port` и `port-range`):

```yaml
proxies:
  - name: "phone · mieru · TCP 42242"
    type: mieru
    server: "203.0.113.10"
    port: 42242
    transport: TCP
    udp: true
    username: "user"
    password: "password"
    multiplexing: MULTIPLEXING_HIGH
    handshake-mode: HANDSHAKE_NO_WAIT
```

## Официальный клиент mieru

- `mieru://` — base64 protobuf, импортируется командой `mieru import config <URL>`.
- `mierus://` — simple-ссылка; не содержит `socks5Port`, поэтому на новом устройстве импорт может
  потребовать ручного задания портов.
- Профиль `client.json` можно сохранить в конфиг mieru через `mieru apply config`.

## Проверка

Стандартная ссылка панели проверена официальным клиентом:

```bash
mieru explain config "$(cat standard-link.txt)"
```

Команда должна вывести профиль с корректными `user`, `servers`, `portBindings`, `mtu`,
`multiplexing`, `handshakeMode`.

## Ограничения

- Hiddify должен быть версии с поддержкой mieru (актуальные сборки 2025–2026; проверено на клиенте
  пользователя). В старых сборках mieru может отсутствовать.
- Если клиент не понимает mieru, используйте Karing/ClashMi/Clash Verge Rev/Shadowrocket с Clash-подпиской.
- Панель не управляет другими протоколами (naive, VLESS и т.п.) — только mieru.
