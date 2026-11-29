# GoSwitch

[![Build & Release](https://github.com/of-tigler/goswitch/actions/workflows/release.yml/badge.svg)](https://github.com/of-tigler/goswitch/actions/workflows/release.yml)
[![Latest Release](https://img.shields.io/github/v/release/of-tigler/goswitch?color=2563EB)](https://github.com/of-tigler/goswitch/releases)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Platform-Windows%20x64-0078D6?logo=windows&logoColor=white)](https://github.com/of-tigler/goswitch/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

**GoSwitch** — лёгкий, быстрый и полностью прозрачный нативный автопереключатель раскладки клавиатуры **EN ↔ RU** для Windows на языке Go.  
Никакого .NET, Electron, сторонних DLL-инъекций и скрытой телеметрии — только один компактный `.exe` (~4 МБ) и чистый WinAPI.

**GoSwitch** is a lightweight, fast, and transparent native **EN ↔ RU** keyboard layout auto-switcher for Windows written in Go — single ~4 MB binary, zero external dependencies, zero telemetry.

---

## Почему GoSwitch? / Why GoSwitch?

| Критерий | **GoSwitch** | Punto Switcher | Mahou |
| :--- | :---: | :---: | :---: |
| Открытый исходный код (Open Source) | ✅ MIT | ❌ Закрытый | ✅ |
| Размер и зависимости | ✅ **1 файл (~4 МБ)**, без рантаймов | Тяжёлый установщик + сервисы | Нужен .NET + внешние `jkl.dll` |
| Без телеметрии и сетевой активности | ✅ **0 сетевых запросов** | ❌ Телеметрия Яндекса | ✅ |
| Защита кода / CLI (`API`, `git`, `cd`) | ✅ Встроена | ⚠️ Частичная | ⚠️ Ручная настройка |
| Откат + автоисключение по `Pause/Break` | ✅ В 1 нажатие | ⚠️ Ручная настройка | ⚠️ Ручная настройка |

---

## Возможности / Features

- **Умное автопереключение (Smart Auto-Switch):**
  - Встроенные сжатые частотные словари (~50 000 EN и ~50 000 RU слов) прямо внутри бинарника.
  - Эвристики невозможных буквосочетаний для точного распознавания раскладки.
- **Защита от ложных срабатываний (Developer-Friendly):**
  - Аббревиатуры в ВЕРХНЕМ РЕГИСТРЕ (`API`, `SQL`, `SSH`, `VPN`, `HTTP` и др.) не переключаются.
  - Частые короткие команды и сокращения (`cd`, `ls`, `git`, `ok`, `don't`) защищены от случайной замены.
- **Мгновенный откат и управление клавишей `Pause / Break`:**
  - Нажатие сразу после автопереключения **возвращает исходное слово** и автоматически добавляет его в постоянный список исключений (`ignored_words` в `config.json`).
  - Нажатие в любой другой момент **принудительно переключает** текущее или последнее введённое слово.
- **Минималистичный системный трей (System Tray):**
  - Динамическая иконка `GS` (синяя — автопереключение активно, серая — пауза).
  - Контекстное меню по ПКМ: вкл/выкл автопереключения, **Запускать с Windows (автозапуск)**, быстрое открытие `config.json`, окно **О приложении**, выход.
- **Гибкие исключения (`config.json`):**
  - Исключения по процессам (например, игры, терминалы или IDE) и пользовательский список слов-исключений хранятся в простом JSON-файле рядом с `GoSwitch.exe`.

---

## Установка и запуск / Installation

1. Скачайте актуальный `GoSwitch.exe` со страницы **[Releases](https://github.com/of-tigler/goswitch/releases)**.
2. Поместите `GoSwitch.exe` в любую удобную папку (рядом автоматически создастся `config.json`).
3. Запустите `GoSwitch.exe` — в системном трее появится синяя иконка `GS`.
4. *(Опционально)* Нажмите ПКМ по иконке `GS` → **«Запускать с Windows (автозапуск)»**.

---

## Безопасность и приватность / Security & Privacy

Программы для переключения раскладки работают с клавиатурным вводом, поэтому доверие к ним критично:
- **100% локальная работа:** `GoSwitch` использует стандартный WinAPI-хук `WH_KEYBOARD_LL` исключительно в оперативной памяти для анализа текущего слова.
- **Никакой сети и логов нажатий:** в коде нет сетевых вызовов, аналитики или сохранения истории ввода на диск.
- **Легко проверить:** весь проект состоит из нескольких небольших `.go`-файлов без CGO и сторонних бинарников.

---

## Сборка из исходников / Building from Source

Требуется Go 1.26+ на Windows (или кросс-компиляция):

```powershell
# (Опционально) Перегенерировать ресурс иконки GoSwitch.exe:
go run github.com/akavel/rsrc@latest -ico GoSwitch.ico -arch amd64 -o rsrc_windows_amd64.syso

# Запуск тестов и сборка:
go test -v ./...
go build -ldflags="-H windowsgui -s -w" -o GoSwitch.exe .
```

---

## Лицензия / License

Проект распространяется под лицензией [MIT](LICENSE).
