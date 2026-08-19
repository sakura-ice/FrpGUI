# FrpGUI

> A cross-platform graphical manager for **frpc** (the frp reverse-proxy client). Lightweight,
> native, and zero-dependency — configure and operate your intranet penetration tunnels without
> hand-editing config files or touching the command line.

![platform](https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-blue)
![license](https://img.shields.io/badge/license-MIT-green)
![UI](https://img.shields.io/badge/UI-Go%20%2B%20Shirei-orange)

- **Author**: Mirai
- **License**: MIT License — FrpGUI's own code is released under MIT; all referenced frameworks and third-party components are used in compliance with their respective licenses, with attributions bundled (see [THIRD-PARTY-LICENSES.md](THIRD-PARTY-LICENSES.md))
- **Upstream**: [frp (fatedier/frp)](https://github.com/fatedier/frp) · Docs <https://gofrp.org>
- **Version**: v1.0
- **Repository**:
  - Gitee: <https://gitee.com/kuriyama-mirai/frp-gui>
  - GitHub: <https://github.com/sakura-ice/FrpGUI>

---

## Background & Intent

FrpGUI was initiated on 2026-08-13 (author Mirai, MIT License) as a third-party graphical
client in the frp ecosystem. Its intent comes from an early requirements document; the core
points are:

- **Audience & value**: let non-technical users easily configure and manage intranet penetration
  tunnels without hand-editing `frpc.toml` or using the command line.
- **Product principles**: cross-platform native, lightweight, zero-dependency — ship a single
  native binary (no GTK/Qt runtime, roughly ~10MB) that runs by double-clicking after download.
- **Tech rationale**: Go + Shirei (pure Go, no CGO, immediate-mode IMGUI, friendly to AI-assisted
  development), aligned with frp's core stack for long-term maintenance.
- **Deployment shape**: host app + a standalone `frpc` binary, invoked via `os/exec`; frpc is
  downloaded by the user from official Releases (never bundled or compiled from source).
- **Collaboration model**: the project is developed primarily through AI conversation, so the code
  stays clear and modular, with Chinese comments at key logic.

> This intent was distilled from the project's early kickoff requirements document; that document
> has served its purpose and its spirit is now merged into this README and the dev docs.

---

## Features

- **Cross-platform native apps**: runs natively on Windows / macOS / Linux with a natural look.
- **Single binary, zero dependencies**: no GTK / Qt runtime; small footprint (roughly ~10MB).
- **Config management**: graphically create, edit, and load `frpc.toml` (server address, port,
  token, and proxy rules with add/edit/delete). Changes **auto-save** — there is no Save button.
- **Process control**: Start / Stop buttons manage the lifecycle of the background frpc child process.
- **Status & logs**: clearly shows states like "Stopped / Running / Start failed / Connection failed",
  and streams frpc logs in a live, auto-scrolling view (with one-click copy; a transient "copied"
  hint appears beside the Copy button).
- **Import / Export config**: import or export `frpc.toml` via a file dialog.
- **System tray (Windows)**: the close button minimizes to the tray; single/double-click the tray icon
  restores the window; the right-click menu has "Main window / Start / Stop / Exit".
- **Multi-language**: ships with 16 languages (Simplified Chinese / Traditional Chinese / English /
  Japanese / Korean / Spanish / Italian / Russian / French / German / Portuguese / Arabic /
  Vietnamese / Indonesian / Thai / Turkish); language packs are drop-in and can be hot-switched
  from the "Language" menu.
- **Font picker**: dynamically enumerates every system font, with a one-click "System Default".
- **Theming**: a single theme dimension. Only two themes are hard-coded fallbacks — "minimal" (light default) and "Dark" (dark base + white text) — which always exist even if every theme file is deleted; the colored themes (blue / green / pink / orange / coffee / mint) are `theme/*.toml` file extensions shipped as examples, deletable and customizable. The "Theme" menu hot-switches and persists; colors are semantic roles and new themes are drop-in (see below).
---

## Download & Run

1. Download the executable for your platform from [Releases](../../releases) (or build from source below).
2. Place the official frp **`frpc` (`frpc.exe`)** in the **same directory** as the FrpGUI executable
   (or ensure it is on your `PATH`).
   - frpc download: <https://github.com/fatedier/frp/releases>
3. Double-click `FrpGUI` (`FrpGUI.exe`) to launch.

> The default UI language is inferred from the OS locale (Simplified Chinese on a Chinese-locale OS,
> otherwise English). User preferences (language, font) are persisted to `settings.json` beside the
> executable.

---

## Screenshots

> The following screenshots are taken on Windows and show the main FrpGUI interfaces.

### Server Configuration

![Server Configuration Interface](docs/imgs/ServerConfigurationInterface.png)

### Proxy Configuration

![Proxy Configuration Interface](docs/imgs/ProxiesConfigurationInterface.png)

### Tools Page

![Tools Interface](docs/imgs/ToolsInterface.png)

### Logs Page

![Logs Interface](docs/imgs/LogsInterface.png)

### Theme Color Selection

![Theme Color Selection](docs/imgs/ThemeColorSelection.png)

### Font Selection

![Font Selection Interface](docs/imgs/FontSelectionInterface.png)

### Language Selection

![Language Selection](docs/imgs/LanguageSelection.png)

---

## Build from source

Requires Go 1.25+ (verified with Go 1.26.x).

```bash
# Run from the repo root
go mod tidy

# Windows (GUI subsystem, no console window)
go build -ldflags="-s -w -H windowsgui" -o FrpGUI.exe ./cmd/frpguiapp

# macOS / Linux
go build -ldflags="-s -w" -o FrpGUI ./cmd/frpguiapp
```

The build output is a single binary `FrpGUI` (or `FrpGUI.exe`).

> The recommended path is the repo's cross-build helper, which sets CGO / `-H windowsgui` /
> per-platform naming for you: `go run ./tools [windows|linux|darwin]`. Artifacts go to a
> per-platform subdir **`build/<platform>-amd64/`** (e.g. `build/windows-amd64/FrpGUI.exe`,
> `build/linux-amd64/FrpGUI`), grouped by platform and ignored by `.gitignore`'s `build/` rule
> (so they never pollute the repo root or get committed). The build helper also mirrors the
> runtime assets (`lang/`, `theme/`, `frpc.example.toml`) next to the binary, so
> `build/<platform>-amd64/` is a self-contained, runnable bundle (the app resolves language
> packs and themes relative to the exe, so no need to launch from the repo root). The manual
> `go build -o` above writes to whatever `-o` path you give it (usually the repo root) and then
> you must place `lang/` and `theme/` next to the exe yourself.

---

## Development & Governance

- [Contributing Guide CONTRIBUTING_EN.md](CONTRIBUTING_EN.md): environment, local build, quality gates, code style, language/theme extension, PR flow.
- [Architecture & Design Contracts ARCHITECTURE_EN.md](docs/ARCHITECTURE_EN.md): module layout, `cfg` concurrency-safety contract, serialization contract, i18n/theme mechanism.
- [Security Policy SECURITY_EN.md](SECURITY_EN.md): supported versions, vulnerability disclosure channel, supply chain & signing, user data handling.
- [Release Process RELEASE_EN.md](docs/RELEASE_EN.md): semantic versioning, tagging, cross-platform builds, signing & checksums.

Reproduce the CI gates locally with one command: `make ci` (gofmt check + `go vet` + `go test -race` + cross-platform build).

## Usage

### Configure frpc

The server settings and proxy rules all map to the standard `frpc.toml` format. You can:

- Fill in "Server address / port / Token" directly in the UI and "Add proxy";
- Every edit **auto-saves** back to `frpc.toml` (there is no Save button — changes persist on the fly);
- Or use "Import config / Export config" to move configs between files.

On first launch, if `frpc.toml` is not found, a default empty config is loaded (the top of the UI shows
"Loaded: Default config"). See the `frpc.example.toml` template in the repo.

### Import / Export config

- **Export**: "save as" the current config to a `frpc.toml` file anywhere; export does **not** change the
  currently loaded profile (it does not switch profiles).
- **Import**: the target file is parsed first. A parse failure pops up an error; on success a **same-named**
  profile is created under `profiles/` (`profiles/<filename>.toml`):
  - frpc **running**: a "import succeeded" popup asks whether to **stop and switch to** the imported config;
    you can cancel, in which case the new config stays in `profiles/` for a later manual switch.
  - frpc **not running**: switch immediately and pop up "import succeeded".

### Start / Stop

Clicking "Start" spawns the `frpc` child process (from the same directory or `PATH`) via `os/exec` and
streams its stdout/stderr logs into the log panel in real time; "Stop" terminates that child by its exact
PID. **The app only manages the frpc it started itself — it will never kill other frpc processes
running on your machine.**

### Startup on boot (Tools page)

The "Tools" page has a "Startup on boot" toggle: when enabled, the app launches automatically at login
(Windows writes a registry `Run` key, Linux writes a `~/.config/autostart` `.desktop`, macOS writes a
`~/Library/LaunchAgents` plist).

- The toggle state is **not** written to `settings.json`; instead it is read live from the OS's own
  autostart entry — the OS is the source of truth, so the state stays correct after the app quits /
  is reinstalled / moves to another drive, with no drift between "JSON says enabled" and "OS actually
  doesn't".
- The Tools page shows the current state (enabled / disabled) live, and clicking "Enable / Disable"
  takes effect immediately.

---

## System tray behavior (Windows)

The close button's behavior depends on frpc's running state:

- **Running**: clicking the close button minimizes to the tray (it does not quit directly); restore from the tray.
- **Stopped**: clicking the close button quits the app directly.

Tray interactions:

- Single / double-click the tray icon → restore the main window
- Right-click the tray icon → menu: Main window / Start / Stop / Exit
- "Exit" cleanly stops frpc, removes the tray icon, and closes the app
- **Mis-click guard**: while frpc is running, disconnect-causing actions — switching profiles from the menu, or choosing "Exit" from the tray menu — pop a confirmation warning that the connection will drop and ask whether to continue; when frpc is not running they execute immediately.

> macOS / Linux have no tray yet; the close button keeps the system default (closes the window).

---

## Logging

The app ships with an async file logger that is handy for troubleshooting and never slows the main
program:

- **Levels**: `DEBUG < INFO < WARN < ERROR`, default `INFO`. The level lives in the `log_level` field of
  `settings.json` and takes effect after a restart.
- **Non-blocking**: every log line is dispatched through a buffered channel to a background goroutine, so
  the caller never blocks (on an extreme channel overflow it drops and counts entries instead of stalling).
- **Month-partitioned, day-file**: `logs/<YYYY-MM>/app-<YYYY-MM-DD>.log` and `logs/<YYYY-MM>/frpc-<YYYY-MM-DD>.log`,
  with the day's file and month folder created automatically at midnight / month-boundary rollover.
- **Two log files**:
  - `app-<YYYY-MM-DD>.log` — the app's own run log (self-check, config load, start/stop, import/export, errors); filtered
    by `log_level`.
  - `frpc-<YYYY-MM-DD>.log` — the raw stdout/stderr of the frpc child process, **always recorded** (frpc carries its own
    levels, so no filtering is applied).
- **Locations**:
  - Windows: `logs/` next to the executable (portable, colocated).
  - macOS / Linux: follows the XDG convention — `~/Library/Caches/FrpGUI/logs` (macOS) or
    `$XDG_CACHE_HOME/FrpGUI/logs` (Linux).
- The live in-GUI log panel still works and is independent of the file logs.
- **On-screen log panel**: a single unified buffer mixes the app's own lines and the frpc subprocess
  output **in arrival order** — no per-frame recompute and no cross-day sort issue. App lines carry an
  `HH:MM:SS` prefix; frpc lines keep `HH:MM:SS.mmm` (ANSI stripped, date dropped). Only the **last 1000
  lines** stay on screen; the fully dated history lives in the files above. Copying selected (or all)
  lines writes them to the clipboard and shows a brief `HH:MM:SS`-prefixed "copied" hint next to the
  Copy button that auto-dismisses after 3 seconds (repeated copies refresh its timestamp).

---

## Languages & Fonts

- Add a language: copy `lang/zh-CN.toml` to `lang/<code>.toml`, translate the right-hand values, and set
  `lang_name` inside the file. No code change needed — the "Language" menu lists it automatically.
- **Hard-coded fallback languages (3, never disappear)**: `zh-CN` (Simplified Chinese), `zh-TW`
  (Traditional Chinese), and `en` (English) are baked into the binary via `go:embed` (see
  `lang_builtin.go`). Even if every `lang/*.toml` is deleted, these three remain selectable — the app
  can never end up with no language to pick. A same-named `<code>.toml` on disk overrides the built-in
  (same-name override, mirroring the theme model). The other 13 languages stay pure file extensions
  (deleting the file drops them from the menu).
- **Language menu order**: `zh-CN` → `zh-TW` → `en` are pinned to the top of the menu; every other
  language (embedded or on disk) follows in ascending alphabetical order, keeping the list stable and easy
  to scan.
- **Default active language**: the persisted choice wins first; otherwise the OS UI language is inferred
  (`detectOSLang` checks `LC_ALL`/`LC_MESSAGES`/`LANG`, then Windows `GetUserPreferredUILanguages`) and
  used if it matches an available pack. **If nothing matches, the app falls back to English (`en`)** so a
  first launch always has a readable UI.
- Fonts are enumerated dynamically from the system in the "Font" menu; you can restore "System Default"
  at any time.

### Font policy: no bundled fonts

FrpGUI **ships and embeds no font files** (Noto Sans included) to preserve the "single binary, zero
dependency, small footprint" goal.

- **Why no embedding**: a real measurement shows `go:embed` barely compresses TTFs — embedding the local
  17.7 MB Noto Sans SC grew the binary by ~17 MB (compression ratio 1.001), i.e. "you pay roughly the raw
  font size". Bundling the full Noto family to cover 800+ scripts would cost hundreds of MB, not worth it.
  See [Development Pitfalls §21](docs/DEVELOPMENT_PITFALLS_EN.md#21-do-not-bundle-fonts-goembed-barely-compresses-ttf-measured-font-embed-cost) for the full measurement.
- **How the app gets glyphs**: via Shirei's font subsystem plus an app-level "font fallback chain" that
  enumerates 16 coverage fonts (Nirmala UI / Leelawadee UI / Microsoft JhengHei / Yu Gothic UI / Nyala /
  Ebrima, etc.) as fallbacks to whatever fonts are already installed on the system — at zero size cost.
- **A rare-script language shows boxes / blank?** If a language (Korean, Thai, Arabic, Devanagari, …)
  renders as tofu or blank, your OS is missing the glyph font. **Install the corresponding font yourself**
  (Windows: Settings → Fonts, or the Microsoft Store for the *Noto Sans* family or the OS-bundled
  Korean/Thai/Arabic fonts; same idea on Linux/macOS), then **restart FrpGUI (or hit refresh in the Font
  menu)** — it is picked up automatically via the fallback chain. No code change, no rebuild needed.

## Theming

Colors are centralized as semantic roles under a single dimension — **theme** — and are drop-in, no code change.

- **Hard-coded fallback themes (2, never disappear)**: `minimal` (light default, neutral-gray macaron + black text) and `dark` (Dark, low-lightness background + white text — the neutral-gray dark variant of "minimal"). Both are hard-coded in the program, so even if every `theme/*.toml` is deleted they remain available; the app can never end up with no theme to pick.
- **File-extension themes (shipped as examples, deletable/editable)**: `blue` / `green` / `pink` / `orange` / `coffee` / `mint` and any other colored theme, each backed by a `theme/<id>.toml` whose `hue`/`sat` decides the colors. They are NOT built in — deleting the file removes it from the menu, and users roll their own by copying an example and changing `hue`.
- **Switch theme**: the "Theme" menu lists the fallbacks first (minimal on top, dark right beneath), then enumerates `theme/*.toml` in alphabetical order; picking one hot-reloads and persists.

Add / customize a light theme: copy any example (e.g. `theme/blue.toml`) to `theme/<id>.toml` and declare just the primary hue/sat —

```toml
theme_name = "Example"   # menu display name
hue = 280                # primary hue 0-360 (purple)
sat = 65                 # primary saturation 0-100
light_tint = 10          # optional: extra interaction sat in light mode (macaron feel)
dark_tint  = 20          # optional: extra interaction sat in dark mode (more vivid; only matters if the theme is dark)
dark_accent_l = 62       # optional: accent lightness L in dark mode (higher = brighter)
```

The remaining roles are derived automatically from hue/sat (light themes via `buildLight`, the dark theme via `buildDark`). Both `minimal` and `dark` are **purely hard-coded** (no toml file — they survive even if every `theme/*.toml` is deleted); to tweak a theme, copy any colored example (e.g. `theme/blue.toml`), rename and change `hue`, or drop a `theme/dark.toml` overriding `dark_accent_l` to fine-tune the dark theme's accent lightness.

---

## Project structure

```
FrpGUI/
├── cmd/frpguiapp/                 # All sources (package main, split into same-package files by concern)
│   ├── main.go                    # Entry: prefs/language/config load, window/icon/tray init, exit cleanup
│   ├── state.go                   # Global app state (unified log buffer, log selection, copy hint, active tab, ...)
│   ├── panels.go                  # RootView and the Server/Proxy/Tools/Log panels
│   ├── menu.go                    # Top menu (Profile/Theme/Font/Language/Help) and font popup
│   ├── handlers.go                # Button callbacks (start/stop/import/export/diagnostics)
│   ├── widgets.go                 # Reusable small UI widgets
│   ├── config.go                  # frpc.toml full-field read/write (custom Marshal/Unmarshal)
│   ├── prefs.go                   # settings.json persistence (lang/font/log level/theme)
│   ├── profiles.go                # Multi-config profiles (profiles/<name>.toml management)
│   ├── clear_creds.go             # Clear-credentials entry (shares the redaction allow-list)
│   ├── logger.go                  # Async, leveled, month-partitioned / day-file logger (app / frpc)
│   ├── crash.go                   # Persists uncaught panics to a crash log
│   ├── diagnostics.go             # Exports diagnostics (redacted settings + frpc + logs in a zip)
│   ├── process.go                 # frpc child-process manager (FrpcManager + log capture)
│   ├── process_{windows,other}.go # Platform split for starting frpc
│   ├── stop_{windows,other}.go    # Platform split for stopping frpc (SIGTERM / hard-kill fallback)
│   ├── integrity.go               # frpc binary integrity check (SHA256 vs baseline)
│   ├── netcheck.go                # Background connectivity / latency test
│   ├── tray_windows.go            # System tray (Windows impl, subclasses WM_CLOSE)
│   ├── tray_{common,other}.go     # Tray shared logic / empty impl elsewhere
│   ├── single_instance_{windows,other}.go  # Single-instance lock (platform split)
│   ├── startup_{windows,linux,darwin}.go   # Autostart (platform split)
│   ├── theme.go                   # Theming (single dimension; hue+sat derive 25 semantic roles)
│   ├── lang.go                    # Language-pack loading and dynamic enumeration (file first, built-in fallback)
│   ├── lang_builtin.go            # Embedded fallback language packs (zh-CN/zh-TW/en, go:embed)
│   ├── locale_{windows,other}.go  # OS language detection (platform split)
│   ├── filepicker.go              # Self-drawn pure-Go file picker (replaces sqweek/dialog)
│   ├── confirm.go                 # Generic confirmation dialog
│   ├── icon/                      # Icon assets (icon.png via go:embed; Windows resource_windows.syso)
│   └── *_test.go                  # 22 test files (coverage gated by go test -race; Go requires them co-located with the source — go build ignores them and they never enter the binary)
├── lang/                          # 16 language packs (zh-CN/zh-TW/en also embedded as built-in fallback + 13 others)
├── theme/                         # 6 color themes (blue/coffee/green/mint/orange/pink); minimal/dark built in
├── profiles/                      # Multi-config presets (runtime user data w/ plaintext tokens; gitignored)
├── tools/                         # Build & supply-chain: build.go (cross-build), sbom.go (SBOM)
├── docs/                          # Architecture / pitfalls / release / security docs (each with an _EN English counterpart)
├── frp_*/                         # Official frpc unpack dir (drop frpc binary here at runtime; gitignored)
├── logs/                          # Runtime logs (month-partitioned; gitignored)
├── frpc.example.toml              # Example config template (committed)
├── go.mod / go.sum
├── Makefile                       # ci / build / sbom / supply-chain targets
├── README.md / README_EN.md / CONTRIBUTING.md / CONTRIBUTING_EN.md / SECURITY.md / SECURITY_EN.md
└── .gitignore
```

> Note: runtime-generated `frpc.toml` (default config) and the build artifact `FrpGUI(.exe)`, plus `profiles/`, `frp_*/`, `logs/` are all excluded by `.gitignore` and not committed; the committed `theme/` holds only 6 color examples, while `minimal`/`dark` are built-in and need no file.

---

## Tech stack

- **Language**: Go
- **GUI framework**: [Shirei](https://pkg.go.dev/go.hasen.dev/shirei) (pure Go, no CGO, immediate-mode
  IMGUI) — fits the "single binary, zero dependencies" goal.
- **Dependencies**: `go.hasen.dev/shirei` (GUI), `github.com/pelletier/go-toml/v2` (TOML parsing),
  `golang.org/x/sys` (platform APIs). The file dialog is a self-drawn pure-Go implementation (`filepicker.go`)
  — no third-party dialog library, no cgo; Windows/Linux ship as `CGO_ENABLED=0` pure-Go binaries, while macOS
  needs `CGO_ENABLED=1` (Shirei's cocoabackend uses AppKit via cgo) and must be built on a Mac (see `tools/build.go`).

---

## Known limitations / Roadmap

- **macOS / Linux tray not implemented**: close quits for now (Windows already handles it by run state:
  running → tray, stopped → quit).
- **File dialog**: self-drawn pure-Go implementation (`filepicker.go`) — no cgo, no third-party dialog
  library (this replaced `sqweek/dialog`).
- **Graceful log shutdown (largely closed)**: normal exits (window close → `app.Run()` returns → `defer`
  cleanup) already flush on all platforms; SIGINT/SIGTERM/SIGHUP are also caught to cover kill/logout/shutdown,
  and the background flush period is 250ms, so an abnormal termination loses at most ~250ms. The only residual
  risk is macOS's Cocoa `exit()` Quit path (bypasses POSIX signals and Go defers).
- Packaging / distribution (installer / signing) is not handled yet.

---

## License

[MIT License](LICENSE) © 2026 Mirai. FrpGUI is a third-party graphical tool in the frp ecosystem,
following frp's open-source spirit. Licenses and attributions for third-party components are listed
in [THIRD-PARTY-LICENSES.md](THIRD-PARTY-LICENSES.md).
