<h1 align="center">ZapretAuto</h1>
<p align="center">Управление Zapret на Windows 10 и 11 · x64</p>
<p align="center">
  <a href="https://github.com/DemonLibe/ZapretAuto-/releases/latest"><img alt="Стабильный выпуск" src="https://img.shields.io/github/v/release/DemonLibe/ZapretAuto-?label=Stable&amp;color=27E9A1&amp;labelColor=191F29&amp;style=for-the-badge"></a>
  <a href="https://github.com/DemonLibe/ZapretAuto-/releases/tag/v3.0.0-alpha.1"><img alt="Попробовать 3.0 Alpha 1" src="https://img.shields.io/badge/Preview-3.0_Alpha_1-8B5CF6?labelColor=191F29&amp;style=for-the-badge"></a>
</p>

ZapretAuto подбирает стратегию для Discord и YouTube, проверяет доступность сайтов и обновляет движок Zapret. В **3.0 Alpha** появились VPN-профили, сравнение времени ответа сайтов и графический интерфейс в Portable.

## Скачать для Windows

| Версия | Portable | Установщик |
| --- | --- | --- |
| [**Стабильная**](https://github.com/DemonLibe/ZapretAuto-/releases/latest) · для повседневной работы | [ZIP · консоль](https://github.com/DemonLibe/ZapretAuto-/releases/latest/download/ZapretAuto-Portable.zip) | [EXE · служба и трей](https://github.com/DemonLibe/ZapretAuto-/releases/latest/download/ZapretAuto.exe) |
| [**3.0 Alpha 1**](https://github.com/DemonLibe/ZapretAuto-/releases/tag/v3.0.0-alpha.1) · для тестирования | [ZIP · графическая версия](https://github.com/DemonLibe/ZapretAuto-/releases/download/v3.0.0-alpha.1/ZapretAuto-3.0-Alpha-Portable.zip) | [ZIP · установщик](https://github.com/DemonLibe/ZapretAuto-/releases/download/v3.0.0-alpha.1/ZapretAuto-3.0-Alpha-Setup.zip) |

> [!IMPORTANT]
> Чтобы попробовать 3.0 и сохранить 2.0.8, закройте действующую программу через **Выход** в трее. Распакуйте **Alpha Portable** в отдельную папку и запустите `ZapretAuto-Portable.exe`. Установщик Alpha заменяет службу после подтверждения. Стабильная версия автоматически на альфу не перейдёт.

Для запуска нужны права администратора. Новый интерфейс использует [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/). Файлы не подписаны. Перед запуском можно [сверить SHA-256 архивов](https://github.com/DemonLibe/ZapretAuto-/releases/download/v3.0.0-alpha.1/SHA256SUMS.txt).

## Что нового в 3.0 Alpha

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

[Инструкция к альфе](docs/alpha.md) · [Код 3.0](https://github.com/DemonLibe/ZapretAuto-/tree/feature/3.0-alpha) · [История версий](CHANGELOG.md)

## Стабильная версия 2.0.8

| Версия | Как работает |
| --- | --- |
| [Установщик EXE](https://github.com/DemonLibe/ZapretAuto-/releases/latest/download/ZapretAuto.exe) | Устанавливает службу Windows, главное окно и значок в трее. Программа и движок обновляются автоматически. |
| [Portable ZIP](https://github.com/DemonLibe/ZapretAuto-/releases/latest/download/ZapretAuto-Portable.zip) | Работает в консоли без установки службы ZapretAuto и автозапуска. Данные хранятся в папке `data` рядом с EXE. |

Для Portable распакуйте архив в доступную для записи папку и запустите `ZapretAuto-Portable.exe`. Права администратора нужны для WinDivert. Для остановки нажмите **Ctrl+C**. Portable обновляет движок автоматически, а обновление самой утилиты устанавливается заменой EXE при сохранении папки `data`.

### Быстрый старт с установщиком

1. Скачайте [ZapretAuto.exe](https://github.com/DemonLibe/ZapretAuto-/releases/latest/download/ZapretAuto.exe) и запустите его.
2. Подтвердите запрос Windows на права администратора.
3. Выберите, запускать ли программу при включении компьютера.

После установки ZapretAuto проверит доступность Discord и YouTube и свернётся в трей. Открыть окно можно через значок рядом с часами, ярлык на рабочем столе или меню «Пуск».

### Управление окном и треем

| Действие | Где найти |
| --- | --- |
| Включить или выключить | Кнопка в окне или меню значка в трее. После установки права администратора для этого не нужны. |
| Настроить автозапуск | Галочка «Запускать при включении компьютера» в главном окне. |
| Проверить обновления | Кнопка «Обновить» доступна для проверки при включённом обходе. Под статусом видны время и результат последней проверки. |
| Открыть журнал | Кнопка «Журнал». |
| Закрыть программу | «Выход» в окне или меню трея. Программа остановит обход, `winws.exe` и драйвер WinDivert. |

Цветной значок в трее означает, что ZapretAuto работает, серый — что обход выключен. Крестик сворачивает окно в трей.

### Что происходит автоматически

- **Подбор настроек.** ZapretAuto проверяет доступность Discord и YouTube с разными стратегиями и выбирает наиболее подходящую. Если доступ ухудшится, программа может подобрать стратегию заново.
- **Обновления.** Пока служба работает, ZapretAuto по умолчанию проверяет обновления самой ZapretAuto в GitHub Releases и движка zapret в сборках Flowseal каждые шесть часов. Запуск службы и открытие окна также могут запустить проверку, если с последней прошло больше десяти минут. Если новая версия движка не запустится, служба вернётся к прежней.
- **Работа в фоне.** Служба запускает движок без консольного окна. Состояние видно в окне программы и в трее.

### Удаление и помощь

Удалить приложение можно через **Параметры → Приложения → ZapretAuto → Удалить** или кнопкой **«Удалить…»** в главном окне. Удаление убирает службу, драйвер WinDivert, настройки, журнал, скачанные файлы, ярлыки, запись автозапуска и исключение Microsoft Defender.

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
./build.sh
```

Скрипт собирает `ZapretAuto.exe` для Windows x64. Ресурсы сборки находятся в `winres/`. Локальная сборка получает версию `dev`. Для сборки с номером версии передайте `VERSION`, например `VERSION=v2.0.8 ./build.sh`. GitHub Actions запускает тесты перед выпуском и добавляет в описание релиза соответствующий раздел из [CHANGELOG.md](CHANGELOG.md). Перед изменением кода добавьте туда раздел для следующей версии. Ручной выпуск доступен через **Actions → Release → Run workflow**.

</details>

## Благодарности

- VPN в версии 3.0 — [sing-box](https://github.com/SagerNet/sing-box)

- Готовые стратегии и списки — [Flowseal/zapret-discord-youtube](https://github.com/Flowseal/zapret-discord-youtube)
- Движок `winws` — [bol-van/zapret](https://github.com/bol-van/zapret)
- Драйвер перехвата пакетов — [basil00/WinDivert](https://github.com/basil00/WinDivert)
