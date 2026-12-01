# Kota — architecture

Kota is layered in the spirit of Domain-Driven Design. The root holds only `main.go`, the
composition root; everything else lives under `internal/`. Dependencies point inwards only:

```
presentation ──► application ──► domain
       │               ▲
       └──► infrastructure (implements application's ports)
```

`domain` imports nothing of Kota's; `application` imports only `domain`; infrastructure never
imports application or presentation. Presentation uses a few infrastructure pieces directly:
`win32` for window handling, `storage.Log` for diagnostics and `system.WatchActiveTool` to feed
the "tool in use" into the settings service.

## Layout

```
main.go                       composition root: builds infrastructure → services → presentation, starts Wails
internal/
  buildinfo/                  name, version, release repo (shared by every layer)
  domain/                     pure rules — no Windows, files or network; fully unit tested
    usage.go                  Usage, Group, Bar, Stat, TokenWindow; expired windows count as 0 %
    selection.go              which limit the pill shows, taskbar providers, tool-in-use first, usage level
    pace.go                   elapsed share of a window, "at this pace … runs out in"
    notification.go           NotificationPolicy: thresholds (general + per provider), once per window, "available again"
    history.go                sampling rule (10 min / ≥ 1 point), 7-day series, charted limits
    budget.go                 monthly budget → bar (BudgetBar, MonthWindow)
    history_csv.go            CSV export of the history (separator / decimal sign passed in)
    schedule.go               adaptive refresh delay
    preferences.go            stored preferences + validation (width, display, pill style, max 2 providers)
    version.go                release version comparison, Release
  application/                use cases; the outside world only through ports.go
    ports.go                  UsageSource, PreferencesRepo, HistoryRepo, AlertRepo, Notifier,
                              ReleaseSource, Autostart, Presence
    settings.go               SettingsService (+ the Settings view the panel shows)
    usage.go                  UsageService: parallel fetch, single-flight, adaptive refresh loop, budget bars
    notifications.go          NotificationService: applies the policy, holds alerts during fullscreen
    history.go                HistoryService (+ CSV export)
    updates.go                UpdateService: daily release check
    taskbar.go                PillRows: what the pill draws for the current data
  infrastructure/
    providers/                Claude, Codex, Antigravity, Gemini CLI, OpenRouter, Copilot, Cursor, Windsurf, JetBrains AI,
                              Anthropic / OpenAI API spend (apispend.go)
                              (+ token parsing, per-day tally, caches)
    storage/                  %APPDATA%\Kota: config.json, history.json, notify-state.json, dock.log,
                              secrets.dat (DPAPI), crash.log
    win32/                    Win32 + COM bindings, taskbar discovery
    system/                   autostart, installer, idle time, active tool, fullscreen, theme,
                              export (regional CSV format, Downloads, show in Explorer)
    github/                   GitHub Releases client
  presentation/
    taskbar/                  native pill(s) (full / compact), tooltip, right-click menu, UI Automation, colours
    panel/                    Wails window handling + API (what the page calls: window.go.panel.API)
    toast/                    notification balloons from their own message-only window
    hotkey/                   global shortcut (RegisterHotKey on its own thread)
  i18n/                       T(), dates/durations in the current language; tr.json (Turkish)
cmd/probe/                    prints provider output as JSON (no UI)
frontend/dist/                index.html, styles.css, core.js (pure helpers), chart.js, app.js
frontend/tests/               node:test tests of core.js / chart.js
```

## Decisions

- **Colours are presentation.** The domain classifies usage as ok / warn / bad (`domain.Level`);
  the pill and the page map levels to colours.
- **Ports are small interfaces in `application`**, implemented structurally: the providers satisfy
  `UsageSource` without importing `application`; `system.Autostart` / `system.Presence`,
  `storage.*Store`, `github.Releases` and `toast.Toaster` satisfy the others.
- **No global wiring.** Services are created in `main.go` and passed in; the notification balloon
  has its own hidden window, so it doesn't depend on the pill.
- **`win32` and `system` instead of one `windows` package**: the low-level bindings are shared by
  presentation and infrastructure, while `system` holds the OS services behind ports.
- **Wording lives at the edge.** The domain returns structured data (an `Alert` has a kind,
  label and numbers, not a sentence); the application and the page turn it into text with
  `i18n.T` / `t()`, keyed by the English wording. `internal/i18n` tests check that every shown
  text has a Turkish entry with the same format verbs.
- **Panics are contained.** Each provider fetch, listener and background loop runs under a
  recover (`application.guard` / `Supervise`); the stack goes to `crash.log`, and fatal runtime
  errors land there too via `debug.SetCrashOutput`.
- **Tests sit with the code they test.** Domain rules and application services are tested with
  fakes; Windows-specific diagnostics are opt-in via environment variables
  (`ACTIVE_DIAG`, `KOTA_TOAST_DIAG`).
