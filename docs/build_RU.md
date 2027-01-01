# SniShaper Руководство по сборке

[中文](build.md) | [English](build_EN.md) | [Русский](build_RU.md)

> Вернуться к [README](README_RU.md)

Проект построен с использованием **Wails v3 + React 19 + MUI** с бэкендом на **Go**. Скрипты `build.sh` (Linux / macOS / WSL) и `build_windows.ps1` (Windows) используют общую матрицу целей и структуру выходных каталогов.

## Содержание

- [Матрица артефактов (14 целей)](#матрица-артефактов-14-целей)
- [Сборка Windows](#сборка-windows)
- [Сборка Linux](#сборка-linux)
- [Версия и канал выпуска](#версия-и-канал-выпуска)
- [Окружение разработки](#окружение-разработки)
- [Непрерывная интеграция](#непрерывная-интеграция)
- [Примечания по кроссплатформенности](#примечания-по-кроссплатформенности)

---

## Матрица артефактов (14 целей)

| Тип | Платформа | Архитектура | Артефакт |
| --- | --- | --- | --- |
| CLI | Windows | `x64` / `x86` / `arm64` | `build/bin/cli/Windows/<arch>/snishaper.exe` |
| CLI | Linux | `x64` / `arm64` | `build/bin/cli/Linux/<arch>/snishaper` |
| CLI | Darwin | `x64` / `arm64` | `build/bin/cli/Darwin/<arch>/snishaper` |
| GUI | Windows | `x64` / `x86` / `arm64` | `build/bin/gui/Windows/<arch>/snishaper.exe` |
| GUI | Linux | `x64` / `arm64` | `build/bin/gui/Linux/<arch>/SniShaper` |
| GUI | Darwin | `x64` / `arm64` | `build/bin/gui/Darwin/<arch>/SniShaper` |

7 CLI + 7 GUI = **14 целей**; каждая папка цели также содержит seed-каталоги `config/` и `rules/`. `x86` существует только для Windows. GUI — это Wails WebView, требует GTK/WebKit (Linux), Cocoa/WebKit (macOS) и сборку фронтенда, поэтому собирается только на нативном хосте той же ОС; CLI — чистый Go (`CGO_ENABLED=0`), все семь целей можно собрать на одном раннере без кросс-тулчейна.

### Флаги

Флаги (`build.sh` / `build_windows.ps1`): `--platform` / `-Platform`, `--arch` / `-Arch`, `--type` / `-Type` (повторяемые; в PowerShell используется форма со списком через запятую, например `-Type cli,gui`), `--all` / `-All`, `--dry-run` / `-DryRun`, `--ci` / `-CI` (без запросов, никогда не экспортирует кросс `CC`/`CXX`), `--cross` / `-Cross` (только локально), `--install-deps` / `-InstallDeps`, `--gtk3` / `-Gtk3`, `--wails` / `-Wails`, `--silent` / `-Silent`, `--help` / `-Help`.

### Примеры

```bash
# Linux / macOS / WSL
./build.sh --all                                            # все 14 целей
./build.sh --type cli --all                                 # все 7 CLI-целей
./build.sh --platform windows --arch arm64 --type cli --type gui
./build.sh --ci --platform linux --arch arm64 --type cli --type gui
./build.sh --dry-run --all                                  # только план
```

```powershell
# Windows
.\build_windows.ps1 -All
.\build_windows.ps1 -Type cli -All
.\build_windows.ps1 -CI -Platform windows -Arch arm64 -Type cli,gui
.\build_windows.ps1 -Platform windows -Arch x64 -Type gui -InstallDeps -BuildMsix
.\build_windows.ps1 -DryRun -All
```

### CI: ARM64 собирается только нативно

Обычный CI (build.yml, push/PR) собирает проект, прогоняет smoke-тесты, Go vet и тесты Go, а также проверку типов и тесты frontend — без упаковки и выгрузки артефактов. Матрица GUI запускает по одной паре (платформа, архитектура) на задание, поэтому ARM64 GUI компилируется только на нативных ARM-раннерах: `linux/arm64` — `ubuntu-26.04-arm`, `linux/x64` — `ubuntu-26.04`, `windows/x64|x86|arm64` — `windows-latest` (Go формирует `windows/arm64` с `CGO_ENABLED=0`, без кросс-тулчейна). Все собираемые в CI CLI-цели — чистый Go (`CGO_ENABLED=0`), и каждое задание матрицы собирает одну цель для своей платформы/архитектуры (Windows/Linux на windows-latest и ubuntu, Darwin/arm64 на macOS-раннере), без кросс-тулчейна. CI больше не собирает и не публикует Darwin/x64 (Intel); эту цель по-прежнему можно собрать локально на Intel Mac. Упаковка (MSIX / zip / tar.gz) выполняется только в release-пайплайне (по тегу или вручную). В режиме `--ci` скрипты не экспортируют `CC`/`CXX`, поэтому в журналах ARM64 не может появиться `aarch64-linux-gnu-gcc` или `osxcross`; задание CI дополнительно проверяет журнал и падает при обнаружении. Версионный ресурс Windows GUI перегенерируется под целевую архитектуру прямо перед линковкой через go-winres (`--arch amd64/386/arm64`, файл `rsrc_windows_<arch>.syso`); в репозитории нет «голого» `.syso`, поэтому сборки Linux/Darwin никогда не линкуют Windows-ресурсные объекты.

### Интерактивный режим

Запуск без флагов выбора открывает интерактивный мастер (язык, тип, платформа, архитектура, опциональный кросс-тулчейн, подтверждение плана).

### Проверка артефактов

Проверка артефактов: `file build/bin/gui/Linux/arm64/SniShaper` (ELF aarch64) либо на Windows `dumpbin /headers ...` / поле machine в PE-заголовке (`0x8664` = x64, `0xAA64` = arm64, `0x014C` = x86).

---

## Сборка Windows

```powershell
# Клонировать репозиторий
git clone https://github.com/SnishaperTeam/SniShaper.git
cd SniShaper

# Полная компиляция (интерактивный режим, автоустановка зависимостей, опционально MSIX)
powershell -ExecutionPolicy Bypass -File .\build_windows.ps1

# Или с PowerShell 7
pwsh -ExecutionPolicy Bypass -File .\build_windows.ps1
```

### Параметры командной строки скрипта сборки

`build_windows.ps1` поддерживает следующие параметры для пропуска интерактивных запросов:

| Параметр | Значения | Описание |
| ------------ | -------------------------------- | ------------------------------------------------------------------ |
| `-Build` | `<система> <режим> <объём>` | Трёхкомпонентная спецификация. **Система**: `windows` / `linux` / `all`; **Режим**: `gui` / `cli` / `all`; **Объём**: `frontend` / `backend` / `all`. Если не указано — интерактивное меню; старый формат `-Build frontend/backend/all` по-прежнему работает |
| `-Lang` | `en` / `cn` / `ru` | Язык подсказок, по умолчанию английский |
| `-Arch` | `x64` / `arm64` / `x86` | Целевая архитектура (принимает псевдонимы amd64/386), по умолчанию хост. `x86` собирает только Windows — Linux (вкл. CLI) и Darwin пропускаются |
| `-InstallDeps` | без значений (флаг) | Выполнить `npm install` перед сборкой фронтенда |
| `-BuildMsix` | без значений (флаг) | Собрать MSIX-пакет после компиляции (требуется WinApp CLI) |
| `-SkipSign` | без значений (флаг) | Пропустить подпись MSIX, выходной файл получит префикс `unsigned_` (требуется `-BuildMsix`) |
| `-Cli` | без значений (флаг) | Дополнительно собрать headless CLI (целевые платформы определяются `-Arch`) в `build/bin/cli/<Platform>/<Arch>/` |
| `-Gtk3` | без значений (флаг) | Использовать GTK3 + webkit2gtk-4.1 для сборки Linux (WSL) (аналог `build.sh --gtk3`) |
| `-Silent` | без значений (флаг) | Тихий режим без интерактивных запросов; по умолчанию `-Build windows gui all` и `-Lang en` |

**Особенности поведения:**

- **Автоповышение прав**: Скрипту требуются права администратора. При запуске от обычного пользователя он перезапускает себя через запрос UAC, передавая все параметры без изменений.
- **Очистка перед сборкой**: Все запущенные процессы `snishaper` принудительно завершаются перед сборкой, чтобы избежать блокировки файлов.
- **Синхронизация версии**: Перед компиляцией бэкенда версия и канал выпуска читаются из `Package.appxmanifest`, синхронизируются в ресурс версии через go-winres и внедряются через ldflags; при сбое go-winres сохраняется текущий ресурс версии и сборка продолжается. `go mod download` выполняется всегда.
- **Упаковка MSIX**: Требуется WinApp CLI (`winget install Microsoft.WinAppCLI`); если сертификат `devcert.pfx` отсутствует, он автоматически генерируется из manifest и устанавливается. Все собранные архитектуры Windows GUI (`-Arch x64,x86,arm64`) передаются как полезная нагрузка, поэтому создаётся один смешанный пакет в каталоге `build/bin/gui/Windows/<name>_<version>_<arch...>.msixbundle` (обычный `.msix` с тем же именем, если собрана только одна архитектура).
- **Сборка Linux (WSL)**: `-Build linux` делегирует `build.sh` через WSL (GTK4 по умолчанию, `-Gtk3` переключает на GTK3, `-Arch` передаётся как `--arch`); если WSL не найден, выводится предупреждение и сборка Linux пропускается.

### Примеры использования

```powershell
# Windows GUI, всё (фронтенд + бэкенд)
.\build_windows.ps1 -Build windows,gui,all

# Windows GUI, только фронтенд
.\build_windows.ps1 -Build windows,gui,frontend

# Linux GUI через WSL, всё
.\build_windows.ps1 -Build linux,gui,all

# Только CLI (headless, кроссплатформенный)
.\build_windows.ps1 -Build windows,cli,all

# Windows + Linux GUI
.\build_windows.ps1 -Build all,gui,all

# Всё: все платформы, GUI + CLI
.\build_windows.ps1 -Build all,all,all

# arm64 + упаковка MSIX
.\build_windows.ps1 -Build windows,gui,all -Arch arm64 -BuildMsix

# Тихий режим (для CI/CD, без взаимодействия)
.\build_windows.ps1 -Silent

# Старый формат по-прежнему работает
.\build_windows.ps1 -Build frontend -Lang cn
.\build_windows.ps1 -Build all -BuildMsix -SkipSign

# Без параметров = интерактивный режим
.\build_windows.ps1
```

---

## Сборка Linux

Сборка Linux использует единый `build.sh` (интерактивное меню: GUI / CLI / оба) и выполняется на хосте Linux (или WSL2 в Windows). Пользователям Windows достаточно запустить `build_windows.ps1` — GTK-зависимости не требуются.

### Зависимости (Ubuntu / Debian)

```bash
# GTK4 + WebKitGTK 6.0 (по умолчанию, только GUI; CLI не требует GTK)
sudo apt-get update
sudo apt-get install -y libgtk-4-dev libwebkitgtk-6.0-dev

# Или использовать GTK3 + webkit2gtk-4.1
# sudo apt-get install -y libgtk-3-dev libwebkit2gtk-4.1-dev
```

### Команды сборки

```bash
# Клонировать репозиторий
git clone https://github.com/SnishaperTeam/SniShaper.git
cd SniShaper

# Интерактивное меню (1 GUI / 2 CLI / 3 GUI+CLI + выбор архитектуры)
./build.sh

# GUI (использует существующий frontend/dist)
./build.sh --gui

# Сначала собрать фронтенд, затем бэкенд
./build.sh --with-frontend

# Использовать GTK3 + webkit2gtk-4.1
./build.sh --gtk3

# Только CLI (headless, кроссплатформенный)
./build.sh --cli

# GUI + CLI
./build.sh --all

# Указать архитектуру (для GUI и CLI)
./build.sh --gui --arch arm64

# x86: только Windows CLI (Linux/Darwin пропускаются)
./build.sh --cli --arch x86
```

Результат сборки записывается в `build/bin/gui/Linux/<arch>/SniShaper` (включая seed-файлы `rules/` и `config/`). TUN / системный прокси требуют root; запускайте с `sudo ./build/bin/gui/Linux/x64/SniShaper`. CLI-бинарники находятся в `build/bin/cli/<Platform>/<Arch>/`.

---

## Версия и канал выпуска

Номер версии и канал выпуска (`release` / `beta` / `alpha` / `rc`) **унифицированы** в корневом файле `Package.appxmanifest`:

```xml
<rel:Version>1.29.0</rel:Version>
<rel:ReleaseChannel>beta.1</rel:ReleaseChannel>
```

И Windows, и Linux сборки читают из этого файла и внедряют значения через ldflags (`snishaper/app.buildVersion`, `snishaper/app.buildChannel`). Отдельного JSON-файла версии в репозитории нет.

---

## Окружение разработки

- `Go 1.27+`
- `Node.js 24+` / `npm 11+`
- Windows: инструментарий MSVC (Wails v3), WinApp CLI (упаковка MSIX)
- Linux: пакеты разработки GTK4 / WebKitGTK или GTK3 (см. выше)
- Режим TUN зависит от сетевого стека gvisor (в Windows включается через build tag `with_gvisor`)

Результаты сборки:

- Ресурсы фронтенда находятся в `frontend/dist`
- GUI Windows: `build/bin/gui/Windows/<arch>/snishaper.exe` (по умолчанию x64)
- GUI Linux: `build/bin/gui/Linux/<arch>/SniShaper`
- CLI: `build/bin/cli/{Windows,Linux,Darwin}/<arch>/snishaper[.exe]`

---

## Непрерывная интеграция

Кроссплатформенные CI-конвейеры:

- **`build.yml`**: запускается при каждом push / PR. Собирает Windows на `windows-latest` и Linux на `ubuntu-26.04` / `ubuntu-26.04-arm`, затем выполняет компиляцию, smoke-тест бинарного файла, Go vet и тесты Go, `tsc --noEmit` и тесты frontend на Vitest.
- **`release.yml`**: единый конвейер релиза для каналов release / beta / alpha / rc. При ручном запуске выберите `channel`; отправка тега `v*` запускает стабильный релиз. Windows-runner создаёт MSIX и портативный архив `snishaper-windows-amd64.zip`, Ubuntu-runner создаёт `snishaper-linux-amd64.tar.gz`, и в конце Windows-runner объединяет артефакты обеих платформ и создаёт GitHub Release. Release notes генерируются LLM (внешний API или локальный экземпляр Ollama на runner, по умолчанию `qwen3.5:2b`); если ни один из них недоступен, используется классифицированный список коммитов.

---

## Примечания по кроссплатформенности

Windows и Linux собираются из одного репозитория, платформозависимые реализации изолируются через Go build tags (например, `//go:build linux` / `windows`). Отдельного Linux-репозитория посещать не нужно.

CLI (headless) поддерживается в подкаталоге `cli/` этого репозитория, разделяя с GUI ту же кодовую базу и механизм версионирования (`Package.appxmanifest`). Сборка выполняется через `build.sh --cli` / `build_windows.ps1 -Cli`; CI и release-пайплайны одновременно выпускают артефакты GUI и CLI.
