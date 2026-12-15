## ZapretAuto 3.0 Alpha 1 · Windows x64

Первый тестовый выпуск с выбором между Zapret и VPN. [Стабильная версия 2.0.8](https://github.com/DemonLibe/ZapretAuto-/releases/tag/v2.0.8) остаётся в канале автоматических обновлений.

**Для первого запуска рекомендуем Portable.** Закройте предыдущую версию через «Выход» в трее. Распакуйте архив в отдельную папку, запустите EXE и подтвердите запрос Windows.

| Файл | Назначение |
| --- | --- |
| [Portable](https://github.com/DemonLibe/ZapretAuto-/releases/download/v3.0.0-alpha.1/ZapretAuto-3.0-Alpha-Portable.zip) | Графическая версия без установки службы |
| [Setup](https://github.com/DemonLibe/ZapretAuto-/releases/download/v3.0.0-alpha.1/ZapretAuto-3.0-Alpha-Setup.zip) | Установщик заменит существующую службу после подтверждения |

### Что изменилось

- Новое окно с четырьмя темами, выбором цвета и настройкой подсветки.
- Импорт VLESS TCP, HTTPS-подписок и полных профилей WireGuard с одним пиром. Хранение профилей через Windows DPAPI.
- Сравнение времени ответа YouTube, Discord, Spotify, Telegram и Twitch по HTTPS. Запускайте проверку отдельно в каждом режиме.
- Раздельный автозапуск службы и значка в трее.

### Ограничения

Нужны WebView2 Runtime и права администратора. Архивы содержат неподписанные EXE. Полная установка, подключение VPN и перезагрузка Windows требуют проверки. OpenVPN и автоматическое обновление подписок пока не поддерживаются. Для StealthSurf передача хеша идентификатора устройства требует отдельного согласия. Не публикуйте личные ссылки и ключи в отчётах об ошибках.

[Инструкция](https://github.com/DemonLibe/ZapretAuto-/blob/v3.0.0-alpha.1/docs/alpha.md) · [Проверки Windows](https://github.com/DemonLibe/ZapretAuto-/actions/runs/49541519638) · [Исходники sing-box 1.12.25](https://github.com/SagerNet/sing-box/tree/v1.12.25)
