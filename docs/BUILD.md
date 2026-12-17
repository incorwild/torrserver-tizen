# Сборка 1.5.1

Сборка состоит из трёх частей: Go ARM shared library, служба Tizen .NET и unsigned WGT. Подпись выполняется отдельно средствами Samsung, собственным профилем владельца ТВ. Скрипты проекта не читают хранилища сертификатов и не принимают пароли.

## 1. Восстановление исходников

Требуется Python 3.9+. Из корня репозитория:

```sh
python3 scripts/prepare.py
```

Скрипт скачивает закреплённый upstream архив, проверяет SHA256, создаёт `.build/server` с наложенными изменениями и удаляет встроенную Firebase-аналитику из HTML до компиляции. Вариант без сети:

```sh
python3 scripts/prepare.py --archive /path/to/pinned-upstream.tar.gz
```

Commit: `4bfe69e8962cf01d8578aca57b2c16b8a5859603`.

SHA256 архива: `0f159fbeb9fe4afa98f300652b5fd98b3e77dfe25e5bdd311c28d89f1d043950`.

Скрипт очищает только ранее созданную директорию `.build/server`. Не храните там свои изменения: редактируйте `server-overlay/` или переносите изменения в него перед повторным запуском.

## 2. Go1.25.7 и патч ARM TLS

Обычный `go build -buildmode=c-shared` создаёт ELF TLS, который данный загрузчик не поддерживает. Для ARM-сборки нужен отдельный Go1.25.7 с патчем из `patches/`. Обычный Go для остальных проектов менять не требуется.

1. Получите Go1.25.7 из [официальных загрузок Go](https://go.dev/dl/) и проверьте контрольную сумму архива.
2. Распакуйте исходники Go1.25.7 в отдельную директорию, например `.build/toolchains/go`.
3. Из этой директории примените патч:

   ```sh
   patch -p1 < /path/to/torrserver-tizen/patches/go1.25.7-tizen-pthread-tls.patch
   ```

4. Пересоберите toolchain по [инструкции Go](https://go.dev/doc/install/source), используя отдельный обычный Go как bootstrap:

   ```sh
   cd src
   GOROOT_BOOTSTRAP=/path/to/bootstrap-go ./make.bash
   ```

Патч меняет ARM `save_g/load_g`, добавляет адаптер pthread TLS и исключает неиспользуемый `runtime.tlsg` из shared-library linking. Проверка ELF ниже обязательна. Патч привязан к этой версии Go; перенос на другой runtime требует отдельной проверки потоков, callback и сборки мусора.

## 3. ARM shared library

Использовался **Zig0.14.1**, target `arm-linux-gnueabi.2.24`, Cortex-A9, ARMv7, VFPv3-D16 и soft-float ABI. Установите эту версию Zig из [официальных загрузок](https://ziglang.org/download/).

```sh
export TIZEN_GO=/path/to/patched-go/bin/go
export ZIG=/path/to/zig-0.14.1/zig
sh scripts/build-arm.sh
```

Результат: `dist/libtorrserver.so`. Скрипт проверяет ELF32 ARM, отсутствие `PT_TLS` и неподдерживаемых ARM TLS relocations. Одна успешная компиляция не подтверждает совместимость с другим телевизором.

## 4. Служба Tizen .NET

Проверенная комбинация: runtime .NET8, Roslyn **Microsoft.Net.Compilers.Toolset4.8.0**, reference assemblies **Tizen.NET4.0.0**. Компилятор запускается через .NET8 с его штатным roll-forward, а целевой framework службы остаётся Tizen4.0.

Возьмите NuGet-пакеты из официального NuGet:

- [Tizen.NET4.0.0](https://www.nuget.org/packages/Tizen.NET/4.0.0)
- [Microsoft.Net.Compilers.Toolset4.8.0](https://www.nuget.org/packages/Microsoft.Net.Compilers.Toolset/4.8.0)

Из Tizen.NET соберите в одной директории DLL из `build/tizen40/ref/` и `lib/netstandard2.0/`. В Roslyn используйте `tasks/netcore/bincore/csc.dll` вместе с соседними файлами зависимостей и runtime configuration.

```sh
export DOTNET=/path/to/dotnet
export CSC_DLL=/path/to/roslyn/tasks/netcore/bincore/csc.dll
export TIZEN_REFS=/path/to/tizen40-reference-dlls
python3 scripts/build-host.py
```

Результат: `dist/torr_streaming.dll`. Параметры компиляции и список reference assemblies формируются без локальных путей разработчика в отслеживаемых файлах.

## 5. Пакет

```sh
python3 scripts/package.py
```

Результат: `dist/TorrServer-Tizen-ARM-1.5.1-unsigned.wgt`. В пакет входят библиотека, служба, запускатель, watchdog, манифесты и лицензии. Подписей, сертификатов, DUID и личных настроек в нём нет. Иконка — логотип TorrServer (`assets/icon.png`, GPL-3.0, из upstream).

Подпишите пакет своим Samsung Partner-профилем по разделу установки в [README](../README.md). Этот гибридный пакет и набор privileges проверялись на одном поколении TV; обычного Public certificate для проверенной конфигурации оказалось недостаточно. Холодный автозапуск на всех моделях не подтверждён: при необходимости открывайте запускатель после включения ТВ.

## Локальные тесты

Для тестов подходит обычный host Go1.25.7; патч runtime относится к ARM-сборке. Интеграционные тесты создают локальные сетевые сокеты.

```sh
go -C .build/server test -tags=nosqlite \
  github.com/anacrolix/torrent ./torr/... ./settings/... ./web/api

go -C .build/server test -race -count=10 -tags=nosqlite \
  github.com/anacrolix/torrent \
  -run 'TestLiveConnectionLimitExistingAndFutureTorrents|TestLivePeerPolicy'

node web/test-watchdog.js
python3 scripts/check-publication.py
```

Отдельные проверки coherent eviction и preload handoff лежат рядом с соответствующей реализацией. Проверка реального ТВ должна дополнительно включать чтение файла больше кэша с SHA256, HTTP Range / перемотки и длительное воспроизведение с наблюдением за памятью и событиями плеера. Журналы прежнего стенда не заменяют такую проверку на новом устройстве.

## Автоматические проверки на GitHub

Шаблон [ci/source-checks.yml](../ci/source-checks.yml) запускает проверку публикации, восстановление upstream, тесты сервера, race detector и тест watchdog. Для включения перенесите его в `.github/workflows/check.yml` и опубликуйте с авторизацией, разрешающей изменение workflows. Actions закреплены на конкретных коммитах, workflow запрашивает только чтение содержимого. Сейчас шаблон не активирован; результаты в `validation/` получены локально.
