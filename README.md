# GoSwitch

Лёгкий нативный автопереключатель раскладки клавиатуры **EN ↔ RU** для Windows на языке Go (без сторонних GUI-фреймворков, .NET и CGO).

A lightweight native **EN ↔ RU** keyboard layout auto-switcher for Windows written in Go (zero external GUI frameworks, no .NET, no CGO).

---

## Возможности / Features

- **Один бинарный файл (~4 МБ) / Single Binary:** без установщиков, зависимостей и фоновых сервисов.
- **Автопереключение по словам / Auto-Switch:** встроенные сжатые частотные словари (~50 000 EN и ~50 000 RU слов) + эвристики невозможных буквосочетаний.
- **Защита от ложных срабатываний / Smart Exclusions:** аббревиатуры в ВЕРХНЕМ РЕГИСТРЕ (`API`, `SQL`, `SSH`, `VPN` и т.п.) и частые технические сокращения (`cd`, `ls`, `git`, `ok`, `don't`) не переключаются.
- **Горячая клавиша `Pause / Break`:**
  - Сразу после автопереключения — возвращает исходное слово и добавляет его в постоянный список исключений (`ignored_words` в `config.json`).
  - В любой другой момент — принудительно переключает текущее или последнее слово.
- **Системный трей / System Tray:**
  - Динамическая иконка `GS` (синяя — активно, серая — пауза).
  - Меню по ПКМ: вкл/выкл автопереключения, **Запускать с Windows (автозапуск)**, открытие `config.json`, окно **О приложении**, выход.
- **Исключения по процессам и словам / Process & Word Exceptions:** настраиваются в `config.json` рядом с `GoSwitch.exe`.

## Сборка из исходников / Building from Source

```powershell
# (Опционально) Перегенерировать ресурс иконки GoSwitch.exe:
go run github.com/akavel/rsrc@latest -ico GoSwitch.ico -arch amd64 -o rsrc_windows_amd64.syso

# Запуск тестов и сборка:
go test -v ./...
go build -ldflags="-H windowsgui -s -w" -o GoSwitch.exe .
```

## Лицензия / License

[MIT](LICENSE)
