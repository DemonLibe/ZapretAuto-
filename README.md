<h1 align="center">ZapretAuto</h1>
<p align="center">Управление Zapret на Windows 10 и 11 · x64</p>
<p align="center">
  <a href="https://github.com/DemonLibe/ZapretAuto-/releases/latest"><img alt="Стабильный выпуск" src="https://img.shields.io/github/v/release/DemonLibe/ZapretAuto-?label=Stable&amp;color=27E9A1&amp;labelColor=191F29&amp;style=for-the-badge"></a>
</p>

ZapretAuto подбирает стратегию для Discord и YouTube, проверяет доступность сайтов и обновляет движок Zapret. В **3.0** появились VPN-профили, сравнение времени ответа сайтов и графический интерфейс в Portable.

## Скачать для Windows

| Версия | Как работает |
| --- | --- |
| [**Установщик EXE**](https://github.com/DemonLibe/ZapretAuto-/releases/latest/download/ZapretAuto.exe) | Служба Windows и значок в трее. Программа и движок обновляются автоматически, пока работает служба. |
| [**Portable ZIP**](https://github.com/DemonLibe/ZapretAuto-/releases/latest/download/ZapretAuto-Portable.zip) | Графическое окно без установки службы. Движок обновляется автоматически. Для обновления приложения замените EXE, сохранив папку data. |

**Переход с 2.0.8.** Дождитесь автоматической проверки работающей службы или нажмите «Обновить». Для запуска Portable сначала закройте установленную копию через «Выход» в трее, затем распакуйте архив и откройте ZapretAuto-Portable.exe.

Для нового интерфейса нужен [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/). Установка, Portable и VPN требуют прав администратора. Файлы не подписаны. [Контрольные суммы SHA-256](https://github.com/DemonLibe/ZapretAuto-/releases/latest/download/SHA256SUMS.txt).

## Что нового в 3.0

<p align="center">
  <img src="docs/alpha-home.png" width="850" alt="Главная страница с выбором Zapret и VPN и сравнением времени ответа пяти сайтов">
  <br><sub>Интерфейс 3.0 в Chromium. Результаты проверок на снимке демонстрационные.</sub>
</p>

| VPN-профили | Внешний вид |
| :---: | :---: |
| ![Импорт профилей](docs/alpha-vpn.png) | ![Светлая тема и фиолетовый акцент](docs/alpha-settings.png) |
| Импорт из буфера обмена или файла | Четыре темы, свой цвет, подсветка и анимации |

1. **Выберите режим.** На главной переключитесь между Zapret и VPN, затем нажмите кнопку питания. В настройках можно отдельно разрешить автозапуск службы и значка в трее.
2. **Добавьте профиль VPN.** Скопируйте HTTPS-ссылку на подписку или ссылку VLESS TCP и нажмите **VPN → Из буфера обмена**. Для WireGuard выберите файл `.conf`. Поддерживается один пир с маршрутом `0.0.0.0/0`. OpenVPN пока не поддерживается.
3. **Сравните соединения.** Нажмите **Проверить** с выключенными режимами, затем повторите с Zapret и с VPN. Таблица хранит последние замеры сеанса для YouTube, Discord, Spotify, Telegram и Twitch. Время ответа HTTPS не гарантирует работу видео или голосовых звонков.

Профили обеих редакций зашифрованы через Windows DPAPI и остаются на компьютере в `%LOCALAPPDATA%\ZapretAuto\Profiles`. Их можно удалить на вкладке VPN. Импорт подписки разовый. Не публикуйте ключи и ссылки на подписки в Issues.

[Инструкция для Windows](docs/windows.md) · [История версий](CHANGELOG.md) · [Предыдущая версия 2.0.8](https://github.com/DemonLibe/ZapretAuto-/releases/tag/v2.0.8)

## Управление программой

- Крестик сворачивает окно в трей. Чтобы отключить подключение и закрыть программу, выберите «Выход» в меню трея.
- Во вкладке «Обновления» видны версии и результаты проверок программы и движка. Для ручной проверки включите режим Zapret.
- Во вкладке «Журнал» можно открыть журнал или скопировать диагностику.
- Установщик позволяет раздельно настроить автозапуск службы и значка в трее. В Portable эти параметры отсутствуют.

## Удаление и помощь

Удалить установленную версию можно через **Параметры → Приложения → ZapretAuto → Удалить**. Профили VPN хранятся отдельно. При необходимости удалите их на вкладке VPN до удаления программы.

<details>
<summary>Что проверить, если Discord или YouTube перестали открываться</summary>

Посмотрите статус и откройте «Журнал». По умолчанию программа проверяет доступность сайтов каждые 30 минут. При одновременной работе с VPN, GoodbyeDPI или другим инструментом перехвата трафика проверьте, сохраняется ли проблема при использовании одного инструмента.

</details>

<details>
<summary>Почему Windows или антивирус показывает предупреждение</summary>

У установщика нет цифровой подписи. ZapretAuto использует драйвер WinDivert для перехвата сетевых пакетов. При установке программа добавляет свою папку в исключения Microsoft Defender.

</details>

<details>
<summary>Удаление версии 1.0.0</summary>

В ранней версии ZapretAuto может отсутствовать в списке установленных приложений. Нажмите **Win + R**, введите команду и подтвердите запрос прав администратора.

```text
C:\ProgramData\ZapretAuto\ZapretAuto.exe uninstall
```

Перезагрузите компьютер. Если папка `C:\ProgramData\ZapretAuto` осталась, её можно удалить. При установке новой версии поверх старой программа сама заменяет старую версию.

</details>

## Для разработчиков

<details>
<summary>Служба, настройки и команды</summary>

ZapretAuto устанавливается как служба Windows. Тип запуска зависит от настройки автозапуска. Служба хранит версии движка в `C:\ProgramData\ZapretAuto\releases`, запускает `winws.exe` и проверяет обновления. После неудачной проверки обновлений служба может повторить её, когда пройдёт 15 минут.

- Настройки — `C:\ProgramData\ZapretAuto\config.json`
- Журнал — `C:\ProgramData\ZapretAuto\zapretauto.log`
- Основные команды ZapretAuto.exe — `status`, `update`, `select`, `uninstall`, `run`

| Поле | По умолчанию | Назначение |
| --- | --- | --- |
| `strategy` | `""` | Фиксированная стратегия. Пустое значение включает автоподбор при `auto_select: true`. |
| `auto_select` | `true` | Автоматический подбор стратегии. |
| `update_interval_hours` | `6` | Интервал проверки обновлений. |
| `health_interval_minutes` | `30` | Интервал проверки доступности сайтов. Значение `0` отключает проверку. |
| `game_filter` | `"disabled"` | Значения `disabled`, `all`, `tcp` или `udp`. |

После изменения настроек перезапустите службу из командной строки Windows (CMD) с правами администратора.

```bat
sc stop ZapretAuto
sc start ZapretAuto
```

</details>

<details>
<summary>Структура проекта</summary>

Структура кода организована по слоям Feature-Sliced Design, адаптированным для Go.

| Слой | Что в нём |
|---|---|
| [App](internal/app) | Точка сборки приложения и маршрутизация команд |
| [Pages](internal/pages/desktop) | Главное окно и значок в трее |
| [Features](internal/features/service) | Установка и управление службой, подбор стратегии и самообновление |
| [Entities](internal/entities) | Релизы zapret, разбор стратегий, конфигурация и состояние |
| [Shared](internal/shared) | Пути, журнал, версия сборки и общие функции Windows |

`main.go` в корне передаёт версию сборки в `app`. Там же хранится ресурс Windows для сборки через `build.sh`.

</details>

<details>
<summary>Тесты, сборка и выпуск</summary>

Для сборки нужны Go 1.24.7 и [go-winres](https://github.com/tc-hib/go-winres). Скрипт ищет `go-winres` в `PATH` и затем в каталоге `$(go env GOPATH)/bin`.

```bash
go install github.com/tc-hib/go-winres@v0.3.3
go test ./...
./build-bundled.sh
```

Скрипт собирает `ZapretAuto.exe` для Windows x64. Ресурсы сборки находятся в `winres/`. Локальная сборка получает версию `dev`. Для сборки с номером версии передайте `VERSION`, например `VERSION=v3.0.0 ./build-bundled.sh`. GitHub Actions запускает тесты перед выпуском и добавляет в описание релиза соответствующий раздел из [CHANGELOG.md](CHANGELOG.md). Перед изменением кода добавьте туда раздел для следующей версии. Ручной выпуск доступен через **Actions → Release → Run workflow**.

</details>

## Благодарности

- VPN в версии 3.0 — [sing-box](https://github.com/SagerNet/sing-box)

- Готовые стратегии и списки — [Flowseal/zapret-discord-youtube](https://github.com/Flowseal/zapret-discord-youtube)
- Движок `winws` — [bol-van/zapret](https://github.com/bol-van/zapret)
- Драйвер перехвата пакетов — [basil00/WinDivert](https://github.com/basil00/WinDivert)
