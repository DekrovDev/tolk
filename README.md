# Tolk

Lightweight native Windows popup translator in **Go** (zero external dependencies, pure Win32 API + UI Automation).

## Features
- Floating **`T`** badge on text selection (drag or double-click) + optional global hotkey (default `Ctrl+Alt+T`)
- Multi-monitor aware popup positioning and automatic `TaskbarCreated` tray recovery
- Supports **DeepL Free/Pro API**, **Google Translate**, **OpenAI-compatible API** (OpenAI, DeepSeek, Groq, OpenRouter, Ollama), **LibreTranslate**, **MyMemory**, and **Lingva**
- Quick language & provider switcher in system tray (`RU`, `EN-US`, `UK`, `DE`, `PL`, `ES`, `FR`, `IT`, `JA`, `ZH`, plus searchable picker for 82 languages)
- Auto-swap `target_lang` <-> `fallback_lang`
- CLI mode: `tolk.exe --text "Hello world" --to RU`

## Build (Windows)

```powershell
# GUI tray app (no console window)
go build -trimpath -ldflags="-s -w -H windowsgui" -o tolk.exe .

# Debug / CLI-friendly build
go build -o tolk-debug.exe .
```

## Config (`%APPDATA%\tolk\config.json`)
Set `"provider"` (`"deepl"`, `"google"`, `"openai"`, `"libre"`, `"mymemory"`, or `"lingva"`), `"api_key"`, and optionally `"api_url"` / `"model"`.
To disable the global hotkey, set `"hotkey": "none"` or `"hotkey": ""` (leading `#` / `//` comment lines are supported).

## Links
- Author links: https://links.dekrov.com
