<p align="center"><img src="docs/logo.png" width="96" alt="Kota logo"></p>

<h1 align="center">Kota</h1>

<p align="center"><b>Your AI usage limits, right on the Windows taskbar.</b><br>
Claude · Codex · Antigravity · Gemini CLI · OpenRouter · GitHub Copilot · Cursor · Windsurf · JetBrains AI ·<br>
Anthropic and OpenAI API spend — one glance, no browser tabs.</p>

<p align="center"><img src="docs/pill.png" alt="Kota on the taskbar"></p>

*Kota* is Turkish for *quota*. It sits next to the Start button and shows how much of your 5-hour
(or weekly) limits you have used, with a marker for how much of the window has passed — so you can
tell at a glance whether you're burning through it faster than the clock.

<p align="center"><img src="docs/panel.png" width="360" alt="Kota panel"></p>

## Features

- **Taskbar pill** — up to two providers, their 5-hour limit (or the most-used one), reset countdown.
  A **compact** style shows just the logo, the percentage and the reset time in a narrow pill:

  <img src="docs/pill-compact.png" alt="Compact pill">
- **Pace marker** — the thin line on each bar is how much of the window has elapsed. Past the line
  means you're ahead of the clock; the panel warns *"At this pace: limit reached in 1h 22m"*.
- **Panel** (click the pill) — every limit of every provider, token totals for the last 5 h / 7 days,
  a **7-day usage chart** and **tokens / spend per day** for the last week.
- **Keyboard shortcut** — `Win+Shift+K` opens and closes the panel (changeable or off in settings).
- **English and Turkish** — follows the Windows display language; can be set in settings.
- **Notifications** — at a warning and a critical threshold (80 % / 95 % by default, adjustable),
  and when a used-up limit is available again. Held back during fullscreen, games and presentations.
  Per provider you can turn them off or set its own thresholds.
- **API spend** — this month's pay-as-you-go spend on the Anthropic and OpenAI APIs (and OpenRouter),
  with spend per day. Set a **monthly budget** and it becomes a bar like any other limit, with the
  same notifications.
- **CSV export** — every limit's readings of the last 7 days into Downloads (Settings → History),
  with Windows' list separator so Excel opens it in columns.
- **Follow the tool you're using** (optional) — the pill shows Claude first while you're in Claude
  Code, Codex while you're in Codex, … including CLIs running inside terminals and editors.
- **All monitors** (optional) — a pill on every taskbar.
- Light / dark theme, drag to reposition, right-click menu, hover tooltip, start with Windows.
- Adaptive refresh: every 2 min while you're active, 15 min when idle, right after a limit resets.
<p align="center"><img src="docs/settings.png" width="360" alt="Settings: per-provider notifications, API keys and a monthly budget"></p>

- Small: one ~15 MB exe, no runtime to install (WebView2 ships with Windows 11).

## Install

With [winget](https://learn.microsoft.com/windows/package-manager/) (once the package is published):

```powershell
winget install Nivtras.Kota
```

Or by hand:

1. Download **Kota-win64.zip** from the [latest release](../../releases/latest) and extract it.
2. Run **Kota.exe**. It offers to install for your user (no admin rights): `%LOCALAPPDATA%\Programs\Kota`,
   a Start menu entry, and an entry in *Settings → Apps* to uninstall. Choose *No* to run it portable.
3. To update, run a newer Kota.exe and choose *Yes* — your settings are kept.

Windows SmartScreen may warn because the exe isn't code-signed yet: *More info → Run anyway*
(see the [code signing policy](#code-signing-policy)).

### What it needs

Sign in to the tools you use; Kota reads their existing local sign-in. A few providers work with a key
you paste into **Settings → API keys** instead:

| Provider | Where the data comes from |
|---|---|
| **Claude** | Claude Code's sign-in (`~/.claude/.credentials.json`, run `claude` → `/login`). Plan limits from Anthropic's usage endpoint; token totals from local Claude Code logs. |
| **Codex** | The Codex app / CLI sign-in (`~/.codex/auth.json`, read-only). Limits from ChatGPT's usage endpoint; tokens from local session logs. |
| **Antigravity** | The running Antigravity app (local language server), or the `agy` CLI when the app is closed. |
| **Gemini CLI** | The CLI's Google sign-in (`~/.gemini/oauth_creds.json`, read-only; run `gemini` once). Daily quota per model tier (Pro / Flash / Flash Lite) from Code Assist. |
| **OpenRouter** | Your API key (Settings → API keys). Key spending limit, prepaid credits and today / this week / this month spend from the documented `/api/v1/key` and `/credits` endpoints. |
| **Anthropic API** | An Admin API key (`sk-ant-admin…`, Settings → API keys; create it at *Claude Console → Settings → Admin keys*, organizations only). This month's spend and spend per day from the [Usage and Cost Analytics API](https://platform.claude.com/docs/en/manage-claude/usage-cost-analytics-api); the data lags by a few hours. |
| **OpenAI API** | An Admin key (`sk-admin-…`, Settings → API keys; *OpenAI Platform → Settings → Organization → Admin keys*). This month's spend and spend per day from the [Costs API](https://platform.openai.com/docs/api-reference/usage/costs). |
| **GitHub Copilot** | A GitHub token (Settings → API keys, `GH_TOKEN`, or a signed-in GitHub CLI). Monthly premium-request quota from Copilot's usage endpoint. |
| **Cursor** | The Cursor app's sign-in (read-only from its local state database). Included usage for the billing cycle, Auto / API model shares and on-demand spend. |
| **Windsurf** | The plan info the Windsurf app caches in its local state database (read-only, nothing is sent). Daily / weekly quota, or prompt credits and flow actions on older plans. Updated while Windsurf runs. |
| **JetBrains AI** | The AI quota JetBrains IDEs save in their config folder (`%APPDATA%\JetBrains\<IDE>\options`, read-only, nothing is sent). Monthly AI credits and top-up credits; the IDE saves it now and then, so it can lag behind. |

Providers that aren't installed are simply hidden. Admin keys can manage your whole organization:
Kota only reads cost reports with them, but create one just for Kota and remove it when you stop
using it.

## Privacy

- Your tokens and keys are only ever sent to the service they belong to (Anthropic, OpenAI, Google,
  OpenRouter, GitHub, Cursor). No analytics, no telemetry, no servers of ours.
- API keys you enter are stored in `%APPDATA%\Kota\secrets.dat`, encrypted with Windows DPAPI for your
  user account; they never appear in `config.json` or in logs.
- Once a day Kota asks GitHub (`api.github.com`) whether a newer release exists, and shows a link
  if so. Nothing is downloaded automatically: **Update now** downloads the release's `Kota.exe`
  from GitHub, checks its SHA-256 against the release and restarts on it. You can turn the check
  off in settings.
- Kota never writes to Codex's, Gemini CLI's or Cursor's credentials, or to Windsurf's or JetBrains' files. For Claude, an expired access token is refreshed the
  same way Claude Code does it and written back with every other field preserved.
- Settings, caches and the 7-day history live in `%APPDATA%\Kota`. If something goes wrong,
  `crash.log` there has the details (no tokens or keys are written to it).

> The usage endpoints Kota uses are not officially documented and may change with tool updates.
> Kota is an independent project, not affiliated with or endorsed by Anthropic, OpenAI or Google;
> product names and logos are trademarks of their respective owners.

## How it works

The code follows a layered (DDD-style) structure; dependencies point inwards only:

```
presentation ──► application ──► domain
       │               ▲
       └──► infrastructure (implements the application's ports)
```

| Layer | Package | What's in it |
|---|---|---|
| Domain | `internal/domain` | The rules, with no Windows/IO: usage types, which limit the pill shows, pace, notification policy, 7-day history, adaptive refresh schedule, preferences, version comparison. |
| Application | `internal/application` | Use cases behind ports: refresh loop, notifications (held during fullscreen), history, update check, settings, the rows the pill draws. |
| Infrastructure | `internal/infrastructure/…` | `providers` (Claude, Codex, Antigravity), `storage` (`%APPDATA%\Kota`), `win32` (Win32/COM bindings, taskbar discovery), `system` (autostart, installer, idle, active tool, fullscreen, theme), `github` (releases). |
| Presentation | `internal/presentation/…` | `taskbar` (the native pills), `panel` (Wails window + the API the page calls), `toast` (notification balloons), `hotkey` (global shortcut). |
| Translations | `internal/i18n` | The English text is the key; `tr.json` holds Turkish. Shared by Go and the page. |
| Composition root | `main.go` | Builds the services and starts Wails. |

Windows 11 has no API for third-party taskbar widgets (the weather widget is part of Explorer), so:

- **Pill** — a GDI-drawn native window, child of `Shell_TrayWnd`. It must be `WS_EX_LAYERED`
  (the Win11 taskbar is DirectComposition; a plain GDI child is invisible).
- **Position** — the Start button is found with UI Automation, on its own thread (calling it from
  the pill's thread deadlocks with Explorer); taskbar changes are followed via `SetWinEventHook`,
  and the pill is re-created on the `TaskbarCreated` broadcast when Explorer restarts.
- **Panel** — the Wails (WebView2) window, a plain top-most popup shown above the pill
  (`frontend/dist`: `index.html`, `styles.css`, `core.js`, `chart.js`, `app.js`).
- **Installer** — the exe copies itself, creates the shortcut with `IShellLink` and an uninstall entry.

See [docs/architecture.md](docs/architecture.md) for the details.

## Build

Requires Go 1.26+ and the [Wails v2 CLI](https://wails.io/docs/gettingstarted/installation).

```bash
wails build -clean -skipbindings -trimpath   # build/bin/Kota.exe
go test ./...
node --test "frontend/tests/*.test.js"       # the page's helpers (Node 22+)
go run ./cmd/probe                           # provider output as JSON, no UI
```

Run a dev build with `--portable` to skip the install prompt. The icon is generated from
`build/logo.svg`'s geometry by `build/makeicon.ps1`.

Translating: every text shown is looked up by its English wording in `internal/i18n/tr.json`;
`go test ./internal/i18n` lists any text without a translation.

Adding a provider: implement it in `internal/infrastructure/providers` (it satisfies `application.UsageSource`) and register it in `providers.Supported()`.

## Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by
[SignPath Foundation](https://signpath.org) (application in progress; until it is approved,
releases are unsigned).

- Releases are built from this repository by GitHub Actions on GitHub-hosted runners
  ([`ci.yml`](.github/workflows/ci.yml)); only those builds are submitted for signing, and every
  signing request is approved by hand. Details: [docs/code-signing.md](docs/code-signing.md).
- Committers and reviewers: [Nivtras](https://github.com/Nivtras)
- Approvers: [Nivtras](https://github.com/Nivtras)
- Privacy policy: see [Privacy](#privacy). Kota sends your tokens only to the service they belong
  to, asks GitHub once a day for a newer release (can be turned off), and sends nothing else.

## License

[MIT](LICENSE)
