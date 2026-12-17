# Подпись и установка

Телевизор принимает только пакет, подписанный сертификатом Samsung для его DUID. Проект публикует **unsigned WGT**: каждый владелец ТВ подписывает его своим сертификатом. Здесь описан проверенный путь через консольную версию [Apps2Samsung](https://github.com/Apps2Samsung/Apps2Samsung) (v3.3.1) на Mac с Apple Silicon. Tizen Studio, Java и .NET для него не нужны. Путь через Samsung Certificate Manager описан в конце.

Сертификаты, пароли и подписанные пакеты в репозиторий не коммитятся. `python3 scripts/check-publication.py` найдёт `.p12`, `.cer`, `.wgt` и файлы подписи.

## Перед началом

- Аккаунт Samsung. Вход выполняется в браузере на этом компьютере. Пароль утилита не получает: Samsung возвращает только токен.
- Компьютер и ТВ в одной сети.
- Developer Mode на ТВ: **Apps**, на пульте `12345`, включить, указать **Host PC IP** — адрес этого компьютера, перезагрузить ТВ. С неверным Host PC IP подпись по DUID ещё возможна, а установка — нет.

## 1. Утилита

Скачайте `Apps2Samsung.Cli-v<версия>-<платформа>` из [Releases](https://github.com/Apps2Samsung/Apps2Samsung/releases) и сверьте SHA256 с `digest`, который GitHub показывает у файла:

```sh
gh api repos/Apps2Samsung/Apps2Samsung/releases/tags/v3.3.1 \
  --jq '.assets[] | select(.name | test("Cli-v3.3.1-osx-arm64")) | .digest'
shasum -a 256 Apps2Samsung.Cli-v3.3.1-osx-arm64.tar.gz
tar -xzf Apps2Samsung.Cli-v3.3.1-osx-arm64.tar.gz
```

## 2. Проверка ТВ

```sh
./apps2samsung-cli tv <TV_IP>
```

Ожидается `ready`, `host <IP этого компьютера>`, версия Tizen и `DUID`. DUID — идентификатор ТВ для сертификата. Не публикуйте его в issue.

## 3. Сертификат и подпись

```sh
./apps2samsung-cli sign dist/TorrServer-Tizen-ARM-1.5.1-unsigned.wgt \
  -o dist/TorrServer-Tizen-ARM-1.5.1-signed.wgt \
  --tv <TV_IP> --partner --samsung-cert
```

- `--partner` обязателен. Пакет использует privileges уровня Partner (`appmanager.kill`, гибридная служба .NET); с Public он не проверялся.
- При первом запуске откроется браузер со входом Samsung. После входа утилита создаёт ключ, получает у Samsung author- и distributor-сертификаты (Partner, срок один год) и подписывает пакет.
- Если Host PC IP указывает на другой компьютер, вместо `--tv` можно передать `--duids <DUID>`.
- Сертификат хранится в папке данных Apps2Samsung (на macOS `~/Library/Application Support/Apps2Samsung/Certificate`) и используется повторно без входа. Проверка: `./apps2samsung-cli cert`.
- Исходный файл не меняется; подписанная копия пишется в `-o`.

## 4. Установка

```sh
./apps2samsung-cli install dist/TorrServer-Tizen-ARM-1.5.1-signed.wgt --tv <TV_IP> -y
curl http://<TV_IP>:8090/echo
# MatriX.147
```

На проверенном ТВ (Q65R, Tizen 5.0) пакет устанавливался, службы запускались, но команда не завершалась после строки `install start`. Ориентируйтесь на ответ `/echo` и `./apps2samsung-cli installed --tv <TV_IP>`. `--launch` вела себя так же. Приложение можно открыть с пульта.

## 5. Резервная копия сертификата — обязательно

Обновление ставится поверх только с **тем же author-сертификатом**. Потеря сертификата означает удаление приложения вместе с его данными и, скорее всего, смену ID пакета (см. ниже).

Apps2Samsung сохраняет копии в `~/Documents/Apps2Samsung/Certificate backups`. Скопируйте эту папку вне компьютера: облако, флешка, менеджер паролей. Перенос на другой компьютер — `./apps2samsung-cli cert --export` и `--import`.

По коду Apps2Samsung при добавлении другого ТВ или новом distributor-сертификате author-ключ сохраняется. Распространяется ли это на продление через год, не проверено.

## Ошибки установки

| Ошибка | Причина | Что делать |
| --- | --- | --- |
| `[118, -12] Package with the same id and different certificate has been already installed` | На ТВ стоит копия с другой author-подписью | Восстановить старый сертификат. Если его нет — удалить приложение на ТВ |
| `Remote closed channel before sending OKAY` при `uninstall` | ТВ отказал в удалении по сети | Удалить на ТВ: **Apps → Settings (шестерёнка) → TorrServer (TV) → Delete**. Убрать плитку с главного экрана недостаточно |
| `[118, -22] Security error: Invalid function parameter <2>` после удаления | ТВ навсегда привязывает ID пакета к первому author-сертификату. Удаление и сброс Smart Hub привязку не снимают | Старый сертификат или сброс ТВ; иначе — новый ID пакета |

Смена ID пакета требует правки `templates/*.xml`, `web/index.html`, `web/service/watchdog.js` и пути к библиотеке в `host/Program.cs`. ID — ровно 10 латинских букв и цифр. В 1.5.1 по этой причине ID сменён с `DoyolX8he6` на `TorrTizen1`.

Перед удалением сохраните настройки сервера и при необходимости список торрентов:

```sh
curl -d '{"action":"get"}' http://<TV_IP>:8090/settings > settings.json
curl -d '{"action":"list"}' http://<TV_IP>:8090/torrents > torrents.json
```

После установки настройки возвращаются запросом `{"action":"set","sets":<содержимое settings.json>}` на тот же адрес.

## Альтернатива: Tizen Studio

Официальный путь — Tizen Studio (CLI или IDE) с Samsung Certificate Extension не старше 2.0.73: Samsung предупреждает, что более старые версии после сентября 2025 года сертификаты не создают. Профиль с **Partner distributor certificate** и DUID ТВ создаётся в Certificate Manager со входом в аккаунт Samsung, см. [Creating Certificates](https://developer.samsung.com/smarttv/develop/getting-started/setting-up-sdk/creating-certificates.html). Подпись:

```sh
tizen package -t wgt -s YOUR_PROFILE -- dist/TorrServer-Tizen-ARM-1.5.1-unsigned.wgt
```

Установка — через Device Manager или `tizen install`, см. [Samsung CLI](https://developer.samsung.com/smarttv/develop/getting-started/using-sdk/command-line-interface.html). Этот путь в рамках 1.5.1 не перепроверялся. Резервная копия профиля (`author.p12`, `distributor.p12`, пароли) нужна так же, как выше.
