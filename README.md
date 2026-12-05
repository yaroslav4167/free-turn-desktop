<div align="center">

<img src="desktop/assets/icon.svg" alt="Логотип FreeTurn" width="88" height="88">

# FreeTurn Desktop

**Ваш VPN. Ваш сервер. Один клиент для Windows, Linux и macOS.**

WireGuard и AmneziaWG через TURN, управление серверами и автоматические обновления.

[![Последний релиз](https://img.shields.io/github/v/release/yaroslav4167/free-turn-desktop?label=%D1%80%D0%B5%D0%BB%D0%B8%D0%B7&style=flat-square)](https://github.com/yaroslav4167/free-turn-desktop/releases/latest)
[![Сборки](https://github.com/yaroslav4167/free-turn-desktop/actions/workflows/build.yml/badge.svg?branch=main)](https://github.com/yaroslav4167/free-turn-desktop/actions/workflows/build.yml)

**[Скачать](https://github.com/yaroslav4167/free-turn-desktop/releases/latest)** ·
[Возможности](#возможности) · [Установка](#установка) · [Сборка](#сборка) · [Поддержка](#поддержка) · [Документация](#документация-и-благодарности)

<img src="docs/screenshots/interface-collage.png" alt="FreeTurn: вход в VK, профили серверов и настройки аккаунта" width="1200">

<sub>Текущий интерфейс в браузерном предпросмотре. Все данные демонстрационные; реальное подключение не выполнялось.</sub>

[Подключение](docs/screenshots/connection.png) · [Профили](docs/screenshots/servers.png) · [Настройки](docs/screenshots/settings.png)

</div>

## Возможности

- VPN одной кнопкой, статистика трафика, пинг и состояние соединения.
- VK Calls с аккаунтом VK или VK Workspace по гостевой ссылке без авторизации; управление аккаунтом и ручной ввод cookies в настройках.
- Импорт и экспорт профилей, настройка VPS по SSH и управление пользователями.
- Списки маршрутизации и обход локальной сети.
- Трей, автозапуск, автоподключение, светлая и тёмная темы, русский и английский языки.
- Автообновление с проверкой SHA-256, резервные копии профилей и диагностика.

> Для VK Calls нужен аккаунт VK; для VK Workspace — гостевая ссылка без аккаунта.
> Сервер должен быть совместим с ядром **v5.x**.
> Старые серверы ядра 3.x несовместимы; приложение не обновляет VPS автоматически.
> Не публикуйте cookies и ссылки с приватными ключами.

## Установка

Скачайте архив из **[последнего релиза](https://github.com/yaroslav4167/free-turn-desktop/releases/latest)**:

| Система | Архив и установка |
| :--- | :--- |
| **Windows x64** | `FreeTurn-Windows-amd64-….zip` → распакуйте и запустите `Install.cmd`. |
| **Linux x64** | `FreeTurn-Linux-amd64-….tar.gz` → распакуйте и запустите `./install-desktop.sh` от обычного пользователя. |
| **macOS Apple Silicon** | `FreeTurn-macOS-arm64-….zip` → перенесите `FreeTurn.app` в `/Applications` или `~/Applications`. |
| **macOS Intel** | `FreeTurn-macOS-amd64-….zip` → та же установка. |

Требуется macOS 13+. При первом VPN-подключении разрешите установку системного helper.
Сборки macOS подписаны ad-hoc, без notarization: если запуск заблокирован, разрешите
приложение в «Конфиденциальность и безопасность», не отключая Gatekeeper.

После установки импортируйте `freeturn://`-профиль или добавьте свой сервер,
выберите источник TURN в профиле и включите VPN. Вход в VK нужен только для
VK Calls. Контрольные суммы архивов — в `checksums.txt`.

## Сборка

Нужны **Go из `go.mod`**, **Node.js 22.18+** и нативные зависимости
[Wails](https://wails.io/docs/gettingstarted/installation). Собирайте на целевой ОС.

**Linux** — GTK3, WebKit2GTK 4.1 и `pkg-config`:

```sh
sh packaging/linux/build-desktop.sh
```

**Windows** — PowerShell 7:

```powershell
./packaging/windows/build-desktop.ps1
```

**macOS** — Xcode Command Line Tools:

```sh
sh packaging/macos/build-desktop.sh
```

Архивы сохраняются в `dist/`. GitHub Actions собирает и проверяет все четыре
платформы перед публикацией.

## Поддержка

Вопросы и ошибки — в **[GitHub Issues](https://github.com/yaroslav4167/free-turn-desktop/issues)**.
Не прикладывайте cookies, приватные ключи и пароли.

FreeTurn — некоммерческий проект для диагностики сетевых соединений.
Добровольная поддержка разработки не является оплатой услуг.

- **ЮMoney:** [поддержать проект](https://yoomoney.ru/to/410015657486824).
- **GRAM:** `UQCouj5CgDFgNgYjoENIll3ROSYkwZOnX0P_iakUDk6FUWPc`

## Документация и благодарности

- [Авторизация VK и совместимость серверов](docs/core-v5.md)
- [VK Workspace и выбор источника TURN](docs/core-5.1.md)
- [Общий Docker-сервер](docs/shared-docker-server.md)
- [Локальная и корпоративная сеть](docs/local-network-routing.md)
- [Устранение неполадок и восстановление](docs/troubleshooting.md)
- [Интеграция с macOS](docs/macos.md) · [Локализация](docs/localization.md)
- [Описание выпуска](RELEASE_NOTES_DESKTOP.md) · [Логотип и иконки](docs/branding.md)

В основе — [FreeTurn Proxy](https://github.com/hackdiaz-dev/free-turn-proxy).
Спасибо авторам ядра, [Android-клиента](https://github.com/hackdiaz-dev/turn-proxy-android)
и десктопных форков; исходные указания авторства сохранены.

Лицензия кода — [LICENSE](LICENSE). Знак адаптирован из Android-клиента;
для этих ресурсов сохранена [GNU GPL v3](docs/licenses/android-branding-GPL-3.0.txt).
