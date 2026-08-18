# FrpGUI — Development Pitfalls & Solutions

> Applies to: frp client GUI (Go + Shirei v0.6.6 IMGUI), Windows / macOS / Linux.
> This document collects the pitfalls hit while building the project — from scaffolding to the
> system-tray feature — with root-cause analysis and the final fixes, for future maintenance.

---

## Table of Contents

1. [Shirei window blank after hide/restore (content-hash render skip)](#1-shirei-window-blank-after-hiderestore-content-hash-render-skip)
2. [System tray: standalone host window CreateWindowExW fails (error 1400)](#2-system-tray-standalone-host-window-createwindowexw-fails-error-1400)
3. [GWLP_WNDPROC constant overflow](#3-gwlp_wndproc-constant-overflow)
4. [Subclassing WndProc must run on the main thread](#4-subclassing-wndproc-must-run-on-the-main-thread)
5. [Intercepting WM_CLOSE must still allow a real exit](#5-intercepting-wm_close-must-still-allow-a-real-exit)
6. [Font picker list overflows with no scrollbar](#6-font-picker-list-overflows-with-no-scrollbar)
7. [settings.json path and window centering](#7-settingsjson-path-and-window-centering)
8. [Window icon: .ico cannot be decoded by the std image package](#8-window-icon-ico-cannot-be-decoded-by-the-std-image-package)
9. [Cross-platform file split compile pitfalls](#9-cross-platform-file-split-compile-pitfalls)
10. [File dialog: sqweek/dialog pulls in cgo](#10-file-dialog-sqweekdialog-pulls-in-cgo)
11. [Process management: never kill the user's own frpc](#11-process-management-never-kill-the-users-own-frpc)
12. [Build flags and go.mod / go.sum](#12-build-flags-and-gomod--gosum)
13. [Font / language hot-reload design](#13-font--language-hot-reload-design)
14. [Stopping frpc misreports "connection failed" (Windows Kill exit code)](#14-stopping-frpc-misreports-connection-failed-windows-kill-exit-code)
15. [Ephemeral hints (e.g. "copied") — avoid timers / goroutines](#15-ephemeral-hints-eg-copied--avoid-timers--goroutines)
16. [Build artifact runs missing language packs / themes](#16-build-artifact-runs-missing-language-packs--themes)
17. [go:embed language-pack drift (embed vs source out of sync)](#17-goembed-language-pack-drift-embed-vs-source-out-of-sync)
18. [Popup opened outside the render loop (hidden window + no frame scheduled)](#18-popup-opened-outside-the-render-loop-hidden-window--no-frame-scheduled)
19. [Autostart uses per-user locations — no UAC/sudo prompt](#19-autostart-uses-per-user-locations--no-uacsudo-prompt)
20. [Bare `go build` leaves a stray frpguiapp.exe in the repo root](#20-bare-go-build-leaves-a-stray-frpguiappexe-in-the-repo-root)
21. [Do not bundle fonts: `go:embed` barely compresses TTF (measured font-embed cost)](#21-do-not-bundle-fonts-goembed-barely-compresses-ttf-measured-font-embed-cost)
22. [Go test sources must live in the tested package's dir; don't create a top-level `test/` folder](#22-go-test-sources-must-live-in-the-tested-packages-dir-dont-create-a-top-level-test-folder)
23. [Self-drawn file picker: Windows drive root `filepath.Dir` returns itself, cannot cross drives](#23-self-drawn-file-picker-windows-drive-root-filepathdir-returns-itself-cannot-cross-drives)
24. [Import/export share the io result branch: export wrongly mutates the "loaded" config name](#24-importexport-share-the-io-result-branch-export-wrongly-mutates-the-loaded-config-name)

---

## 1. Shirei window blank after hide/restore (content-hash render skip)

**Symptom**
Minimize to tray (actually `ShowWindow(SW_HIDE)`), then restore from tray (`SW_RESTORE`). The window
stays blank for a long time; it only repaints after a long wait, or specifically when you "hover over a
button" — which makes it snap to visible instantly.

**Root cause (the key one)**
Reading Shirei's source (v0.6.6, `win32backend_windows.go`): `produceFrame()` has a **content-hash skip
optimization** — when `havePresented && content hash unchanged && size unchanged`, it sets
`skipped=true` and skips the whole frame, never calling `renderAndPresent`.

On restore the UI content is identical, so the hash still matches → skipped → blank. This matches the
symptom exactly:

- A plain mouse move only sets `dirty=true`, but `produceFrame` is still skipped because the hash
  matches → no paint.
- Only **hovering a button changes the UI hash** (the button highlight state changes) →
  `skipped=false` → real repaint → looks like "moving over a button makes it snap visible".

Two wrong early guesses (both wrong): ① the hwnd timer had stopped; ② the message loop was blocked by
`GetMessage` and `InvalidateRect` couldn't get through. Actually `InvalidateRect` *does* trigger
`WM_PAINT → onPaint → produceFrame`, but the hash hit still swallows the paint.

**Fix**
In `restoreMainWindow()`, after restoring the window, **send a `WM_SIZE`**:

```go
procShowWindow.Call(uintptr(mainHWND), swRestore)
procSetForegroundWin.Call(uintptr(mainHWND))
// Key: WM_SIZE makes Shirei set havePresented=false, defeating the hash-skip and forcing a full repaint
procSendMessageW.Call(uintptr(mainHWND), wmSize, swRestore, 0)
procInvalidateRect.Call(uintptr(mainHWND), 0, 0)
```

`WM_SIZE` is exactly the message Windows itself sends on "minimize → restore", so it's standard and
harmless. The `wmSize` handler sets `havePresented=false` and `dirty=true`, so the hash-skip condition
no longer holds and the frame is force-repainted.

**Lesson**
For any "refresh / force repaint a Shirei window" scenario, watch out for this content-hash skip.
`RequestNextFrame()` / `InvalidateRect()` alone are not enough — they only guarantee `onPaint` is
called, but `produceFrame` can still swallow the paint on a hash hit. To actually paint, either send
`WM_SIZE` (sets `havePresented=false`) like here, or deliberately change the UI hash.

---

## 2. System tray: standalone host window CreateWindowExW fails (error 1400)

**Symptom**
During tray init the process died / no tray icon appeared, and it was unclear whether the app had even
started the tray or had already exited.

**Root cause**
To receive tray callbacks (`Shell_NotifyIconW`'s `WM_APP+1` notification), we first created a standalone
`HWND_MESSAGE` hidden host window (`CreateWindowExW(..., HWND_MESSAGE, ...)`). On this machine that call
returned **error 1400 (ERROR_INVALID_WINDOW_HANDLE)**, aborting the whole tray init mid-way (a later
`log.Fatal`/panic), so icon registration and subclassing never ran.

**Fix**
Drop the standalone host window entirely and use the **Shirei main window** directly as the notify
window (`NOTIFYICONDATA.hWnd` points at the main window handle). The tray goroutine polls for the main
window with `FindWindowW("shireiWindowClass", 0)`, then registers the icon and subclasses its `WndProc`.
No self-created window is needed.

**Lesson**
Don't assume you can freely `CreateWindowExW` an `HWND_MESSAGE` window in every Windows environment.
Prefer reusing an existing window handle (the Shirei main window) as the notification target.

---

## 3. GWLP_WNDPROC constant overflow

**Symptom**
`SetWindowLongPtrW(hwnd, GWLP_WNDPROC, ...)` with the literal `-4` (`GWL_WNDPROC`) errored with a
uintptr overflow / negative value.

**Root cause**
On 64-bit-pointer platforms `GWLP_WNDPROC` is `-4`, but a Go literal `-4` converted straight to `uintptr`
overflows.

**Fix**
Use the bit-complement form:

```go
const gwlpWndProc = ^uintptr(3) // equivalent to -4, but safe
```

**Lesson**
Windows index-style constants (`GWLP_*` / `GWL_*`) written into `uintptr` should always be expressed as
`^uintptr(n)` to represent the negative value without literal overflow.

---

## 4. Subclassing WndProc must run on the main thread

**Symptom**
Subclassing the main window from the tray goroutine via `SetWindowLongPtrW` + `syscall.NewCallback`
behaved erratically or crashed.

**Root cause**
The Win32 window-procedure callback (`NewCallback`) and the main window's message loop are both bound to
the thread that created the window (the main / UI thread). Changing `WndProc` from another goroutine, or
using the callback as an ordinary goroutine function, breaks cross-thread window rules. `GetMessage`
blocks on the main thread waiting for messages, so UI ops posted from a sub-thread aren't handled
promptly.

**Fix**
Introduce a cross-thread command channel `trayCmdCh chan func()` (declared in the cross-platform file
`tray_common.go`, so it compiles on every platform). The tray goroutine only pushes closures that must
run on the main thread (`queueOnUI()`) — subclassing, frpc toggling — into the channel. `RootView`
(Shirei's per-frame callback, running on the main thread) drains and executes them each frame.

**Lesson**
Win32 UI operations must return to the main thread. Don't touch windows directly from another goroutine;
use a "channel + drained each frame by the main loop" pattern to dispatch tasks back to the UI thread.

---

## 5. Intercepting WM_CLOSE must still allow a real exit

**Symptom**
Wanted "close → minimize while running; Exit menu → really quit", but the Exit menu click wouldn't close
the app.

**Root cause**
The subclassed `trayMainProc` intercepted `WM_CLOSE` and always did `SW_HIDE`, never handing the "exit"
path back to the default window procedure (`DefWindowProc`), so `WM_CLOSE` never reached the logic that
actually destroys the window.

**Fix**
Use a `trayExiting` flag to distinguish the two semantics:

- `trayExiting == true` (triggered by the Exit menu): stop frpc, remove the tray icon, then **call the
  original `origMainProc`** so `WM_CLOSE` flows normally to destruction.
- Otherwise: intercept `WM_CLOSE` and switch to `SW_HIDE` (minimize to tray).

**Lesson**
Subclassing only "intercepts and rewrites". When you need to let something through, hand the message back
to the original `WndProc`, or the default behavior (including exit) is lost.

---

## 6. Font picker list overflows with no scrollbar

**Symptom**
The "Font" popup lists many system fonts; the list overflowed the popup with no scrollbar.

**Root cause**
The list container originally used `NoClip()` (no clipping) and had no height constraint. In immediate-mode
IMGUI a container won't auto-limit its own height to trigger internal scrolling. Adding `Grow(1)` only
makes it grow, never shrink the overflow.

**Fix**
Switch the list container to `Clip()` (enable clipping) and add `MaxHeight(boxH-120)` to cap its height so
it scrolls when overflowing. Also move the currently selected font to the top of the list and give the
selected row a darker background for emphasis.

**Lesson**
Long scrollable lists in Shirei (immediate mode) must be explicitly `Clip()`-ed and height-capped, or
they both overflow and lack a scrollbar.

---

## 7. settings.json path and window centering

**Requirement**
Persist user prefs (language, font) to `settings.json` next to the executable, and center the window on
the primary monitor by default.

**Pitfalls**
- `os.UserConfigDir()` puts the config under the system user dir (e.g. `%AppData%`), not "beside the exe".
- `app.CenterWindow()` must be called **before** `app.Run()` or it has no effect; Shirei handles
  per-platform centering in its backend.

**Fix**
- `initPrefs()` uses `os.Executable()` to get the exe path and `filepath.Dir(exe)/settings.json` as the
  config path (falls back to cwd when the exe can't be resolved). `settings.json` is excluded by
  `.gitignore` and not committed.
- In `main()`, call `app.CenterWindow()` after `SetupWindow(...)` and before `Run(...)`.

---

## 8. Window icon: .ico cannot be decoded by the std image package

**Symptom**
Trying to use a `.ico` for the title bar / taskbar icon failed because Go's standard `image` package
can't decode `.ico`.

**Root cause**
The standard `image` package does not support `.ico` decoding.

**Fix (two tracks)**
- Window icon (title bar / taskbar / Alt-Tab): `go:embed icon/icon.png` inlines a PNG, then at runtime
  `app.SetupIconBytes(iconPNG)` (must be before `Run`). Shirei decodes the PNG into an HICON.
- EXE file icon (what you see in Explorer): use `icon_windows.rc` + `windres` to produce
  `resource_windows.syso` embedding a multi-size `.ico`, effective only on Windows builds.

**Lesson**
Runtime window icon → embedding PNG; file icon → `.syso` resource. They serve different roles; don't
conflate them.

---

## 9. Cross-platform file split compile pitfalls

**Pitfall**
Splitting platform-specific implementations with `//go:build windows` / `//go:build !windows` makes it
easy to miss:

- **Every symbol must exist on every platform.** E.g. `RootView` references `trayCmdCh`; if it were
  declared only in `tray_windows.go`, non-Windows builds would fail to find the symbol. So the
  cross-platform `trayCmdCh` lives in the tag-less `tray_common.go`.
- **Build tags must be mutually exclusive and complete**, or some platform ends up with "zero
  definitions" or "double definitions", both of which fail to compile.

**Fix**
Platform-specific implementations come in pairs: `locale_windows.go`/`locale_other.go`,
`process_windows.go`/`process_other.go`, `tray_windows.go`/`tray_other.go` (tray_other is an empty
implementation elsewhere, keeping the default close=exit). Cross-platform symbols go in tag-less files.

---

## 10. File dialog: sqweek/dialog pulls in cgo

**Symptom**
Previously, on macOS/Linux the "import/export config" file picker used `sqweek/dialog`, which pulled in
a cgo dependency.

**Pitfall**
cgo breaks the "pure-Go single binary, zero dependencies, trivial cross-compile" goal — building the
macOS/Linux version from Windows then requires the matching platform's C toolchain, or it fails.

**Status / plan**
Resolved. `sqweek/dialog` has been fully removed (gone from `go.mod`/`go.sum` and all imports). The
"import/export config" picker is now a self-drawn pure-Go IMGUI implementation (`filepicker.go`), so
Win/macOS/Linux all build as `CGO_ENABLED=0` single binaries with no cgo toolchain needed.

**Lesson**
When chasing "zero-dependency single binary", be wary of any third-party package that brings in cgo,
especially for an edge interaction like picking a file.

---

## 11. Process management: never kill the user's own frpc

**Symptom**
While debugging the tray, an attempt to "clean up stuck frpc" killed *all* frpc processes on the machine,
including the frpc the **user was actively using**, causing a service interruption.

**Lesson**
Only manage the frpc child process **this program spawned itself** via `os/exec`, stopping it by exact
PID. **Never** use broad matches like `taskkill /im frpc.exe /f` to kill processes globally. Cleanup
only targets orphan processes this program created, and only after confirming with the user.

---

## 12. Build flags and go.mod / go.sum

**Build command (Windows, no console window)**

```bash
go build -ldflags="-s -w -H windowsgui" -o FrpGUI.exe ./cmd/frpguiapp
```

- `-H windowsgui`: produce a GUI-subsystem binary so no black console pops up (Windows only).
- `-s -w`: strip the symbol table and debug info to shrink size.
- Other platforms: `go build -o FrpGUI ./cmd/frpguiapp` (drop `-H windowsgui`).

**What are go.mod and go.sum**
- `go.mod`: **module identity + dependency version declarations.** Records the module path (e.g.
  `FrpGUI`), the Go version, and direct/indirect dependencies with their semantic versions (e.g.
  `go.hasen.dev/shirei v0.6.6`, `github.com/pelletier/go-toml/v2 v2.x`).
- `go.sum`: **dependency hash fingerprints.** Records the cryptographic hash of each dependency module
  (and its `go.mod`) to verify the downloaded dependency hasn't been tampered with and to guarantee
  reproducible builds. It doesn't decide "which version", only ensures "the version you got is the one
  locked originally".

**Lesson**
After changing dependencies run `go mod tidy` to sync both; commit `go.mod`/`go.sum` together.

---

## 13. Font / language hot-reload design

**Font**
- At runtime enumerate every system font dynamically via Shirei's `AllFontFaces()`, list them in a popup,
  with a one-click "restore system default".
- The selected font is moved to the top of the list and given a darker background for easy recall.

**Language**
- Language packs are drop-in: `lang/<code>.toml`. Adding a language is just dropping a toml (with a
  `lang_name` key) — **no code change**; the language menu lists each pack by its own display name.
- The default language is inferred from the OS locale (`detectOSLang`: checks `LC_ALL/LC_MESSAGES/LANG`
  first, then Windows `GetUserPreferredUILanguages`), then `matchLang` matches against available packs,
  falling back to `en` on failure.
- All UI text goes through `T(key)` / `Tf(key, args...)`; a missing key returns `!key` so untranslated
  keys surface during development.

**Lesson**
For "easily extensible" needs like multi-language / multi-font, a "data-driven + runtime enumeration"
approach costs far less to maintain than hard-coded branches.

---

## 14. Stopping frpc misreports "connection failed" (Windows Kill exit code)

**Symptom**
On Windows, after clicking Stop, the status bar still showed "connection failed", as if the stop went wrong.

**Root cause (the key one)**
An intentional stop on Windows goes through `TerminateProcess` (Kill), so frpc exits with code 1; the old wait goroutine treated any non-nil `cmd.Wait()` as `conn_failed`. On Linux/macOS a SIGTERM exit is graceful (code 0). So a user-initiated stop was misclassified as a crash / connection failure.

**Fix**
Add a `stopping` flag to `FrpcManager`: `Stop()` sets it when a stop is in progress, `Start()` clears it. The pure `exitStatus(err, intentional)` returns `stopped` when `err == nil` OR `intentional`, otherwise `conn_failed`. The wait goroutine sets status from it, no longer misreporting an intentional stop as a failure.

**Lesson**
Cross-platform process management must distinguish an intentional stop from an abnormal exit: Windows' Kill exit code differs from a graceful exit — don't treat every non-zero exit as failure.

---

## 15. Ephemeral hints (e.g. "copied") — avoid timers / goroutines

**Symptom**
After copying logs, show a timestamped "copied" hint next to the Copy button that vanishes after 3s; repeated copies within 3s must refresh the hint (no stacking, no new timer).

**Root cause (the key one)**
IMGUI redraws every frame; a `time.AfterFunc` / separate goroutine to "auto-dismiss" fights the render loop for state, and repeated triggers spawn stacked timers that are hard to clean up.

**Fix**
Use the "render-loop expiry check" pattern: `setCopyHint()` only writes a `logCopyHint` string plus a `logCopyHintUntil` timestamp (main thread only, no lock). While rendering, if `time.Now().Before(until)` show it and call `RequestNextFrame()` that frame to keep refreshing; on expiry clear it that frame. Repeated copies just bump `until` — natural overwrite, no stacking.

**Lesson**
For ephemeral UI state under Shirei/IMGUI, prefer "record an expiry time + check per frame" over timers/goroutines: no race, and repeated triggers overwrite naturally.

---

## 16. Build artifact runs missing language packs / themes

**Symptom**
After `go run ./tools` outputs the binary to `build/windows-amd64/FrpGUI.exe`, running it from that folder shows missing languages (only the 3 built-in) and themes (only the 2 built-in) — like the assets weren't shipped.

**Root cause (the key one)**
The app resolves `lang/` and `theme/` relative to the executable (`langDirs()` / `themeDirs()` prefer `<exe_dir>/lang`, with cwd only as a dev fallback). The build script only emitted the binary and never carried the runtime assets along — the output dir had no `lang/`, `theme/`.

**Fix**
After compiling, `tools/build.go` calls `copyAsset()` to recursively copy `lang/`, `theme/`, and `frpc.example.toml` into the output dir (pure-Go `copyDir` / `copyFile`, no cgo). Now `build/<platform>-amd64/` ships complete assets and runs standalone.

**Lesson**
Any app that resolves resources relative to the executable must have its build step copy runtime assets into the artifact dir, or it loses resources when run from elsewhere.

---

## 17. go:embed language-pack drift (embed vs source out of sync)

**Symptom**
To keep the app usable after every `lang/*.toml` is deleted, zh-CN / zh-TW / en are baked in via `go:embed`; but editing text only under repo-root `lang/` didn't change the UI after a rebuild.

**Root cause (the key one)**
The embed reads toml from `cmd/frpguiapp/builtinlang/`, a snapshot separate from repo-root `lang/`; without an explicit sync, edits to the root copy never reach the binary.

**Fix**
`tools/build.go` gained `syncBuiltinLangs()`, which mirrors `lang/{en,zh-CN,zh-TW}.toml` into `builtinlang/` before `go build`. The rule: repo-root `lang/` is the single source of truth, the embed is just a compile-time snapshot — edit once, the build syncs automatically.

**Lesson**
When `go:embed`-ing a resource that also exists as a file, add a pre-build sync step from the canonical source, or you end up with two sources of truth and edits that silently don't take effect.

---

## 18. Popup opened outside the render loop (hidden window + no frame scheduled)

**Symptom**
While frpc is running, choosing "Exit" from the system-tray right-click menu should pop a "this will stop frpc and drop the connection, continue?" confirm dialog — but in practice the dialog only appears once the mouse is moved over the app window; otherwise nothing happens.

**Root cause (the key one)**
The tray menu callback (`trayMainProc`, i.e. Shirei's main window Win32 WndProc) runs outside the render loop, and the app is usually "minimized to tray" at that moment (the window was hidden via `ShowWindow(SW_HIDE)`):
1. The window is hidden, so even if the popup were drawn it lands on an invisible window DC — the user can't see it at all;
2. The path that calls `openConfirm` is not inside a `RootView` frame, so nothing calls `RequestNextFrame()` to schedule the next frame. Shirei's frame loop is on-demand: with no input event it produces no new frame — so even "that one frame on the hidden window" never happens, until the mouse moves over the window and generates input that triggers a repaint.

**Fix**
Added `trayConfirmExit()`: **first `restoreMainWindow()` to make the hidden window visible → then `openConfirm()` to show the dialog → finally `requestFrame()` (`shirei.RequestNextFrame()`) to force-schedule the next frame**. All three are required:
- Restore the window but skip the frame request: the window is visible, but the loop is still idle and the popup may not appear until input (unstable);
- Request the frame but skip restoring the window: the frame is drawn, but onto a hidden window, so the user can't see it.
Additionally, `confirmPopup()` now calls `RequestNextFrame()` at the top so the popup keeps driving the frame loop while open, guaranteeing the backdrop/buttons draw and stay interactive immediately (same pattern as the ephemeral hint in section 15) — robust whether the popup is opened from a menu or the tray.

**Lesson**
- Any popup/dialog triggered "outside the render loop, with the window possibly hidden" (classic case: a Win32 tray/message callback) MUST **explicitly restore window visibility + `RequestNextFrame()` to wake the frame**, or you get the bizarre "only shows once the mouse moves over the window" behavior.
- This is two facets of the same class of problem as section 1 of this document (hide→restore needs `WM_SIZE` to defeat the content-hash skip): section 1 solves "drawn onto a hidden window", this section solves "drawn but the frame loop was never woken"; the two often must be used together.

---

## 19. Autostart uses per-user locations — no UAC/sudo prompt

**Symptom / question**
When implementing an "autostart at login" toggle, it's natural to worry: does this feature have to ask the system for admin/root elevation? Will clicking "enable autostart" pop a UAC / sudo prompt or fail to write to the registry / directory?

**Conclusion (key)**
All three platform implementations use **per-user** autostart locations and therefore **need no elevation** — no permission prompt of any kind appears:

| Platform | Autostart location | Elevation needed? |
| --- | --- | --- |
| Windows | `HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Run` | No (HKCU is writable by the current user) |
| Linux | `~/.config/autostart/*.desktop` (XDG spec) | No (user home is writable) |
| macOS | `~/Library/LaunchAgents/*.plist` | No (user home is writable) |

Only "machine-wide / all-users" autostart (e.g. Windows `HKLM`, Linux `/etc/xdg/autostart`, macOS `/Library/LaunchAgents`) requires admin rights — which this project deliberately avoids, so there is no UAC/sudo risk.

**Platform implementation notes (verified and hardened)**
- **Windows**: writes the `FrpGUI` value under `HKCU\...\Run` (value is the quoted full exe path). `isAutostartEnabled()` now does an **exact full-path** comparison against what `enableAutostart` wrote (previously it only did a `Contains` on the basename, which would falsely report "enabled" when two exes share a basename in different dirs). Writing to HKCU needs no admin; only writing to HKLM would trigger UAC, which this project never does.
- **Linux**: in a `.desktop` file the space in `Exec=` separates arguments, so an exe path containing spaces would break; the path is now escaped as `\ `. The XDG autostart file lives in the user's home, so no root is required.
- **macOS**: a plist under `~/Library/LaunchAgents` is auto-loaded by launchd at the **next login** (no manual `launchctl load` needed); the `Label` must be the canonical identifier `com.frpguiapp.gui` (previously the filename `com.frpguiapp.gui.plist` was mistakenly used as the Label — fixed). Also in the user's home, no admin needed.

**Lesson**
- Prefer per-user locations for "autostart": no elevation, no prompt, writable under normal privileges — smoothest UX.
- Only reach for machine-wide locations (and the elevation UI that comes with them — that's where UAC/sudo actually appear) if the product genuinely needs "autostart for all users"; don't default to it.
- Cross-platform autostart "permissions" really come down to "does the location belong to the current user?" — if yes, no prompt; if it belongs to the system, a prompt appears.

---

## 20. Bare `go build` leaves a stray frpguiapp.exe in the repo root

**Symptom / question**
After every build or compile check, a `frpguiapp.exe` (on Windows) appears in the repo root, even though the real build script `go run ./tools` puts artifacts in `build/windows-amd64/FrpGUI.exe`.

**Root cause**
`tools/build.go` explicitly passes `-o build/<os>-<arch>/FrpGUI(.exe)`, so all artifacts land under `build/` and never touch the repo root. The stray `frpguiapp.exe` comes from a **bare `go build ./cmd/frpguiapp` without `-o`**: on Windows `go build` defaults the output name to `frpguiapp.exe` and drops it in the current directory (the repo root). Using `go build ./cmd/frpguiapp` as a "compile check" triggers this leftover.

**Why it never gets committed**
`.gitignore`'s `*.exe` already ignores `frpguiapp.exe`, so git never tracks it — it's just visually noisy and clutters the root.

**What to do instead**
- Use `go run ./tools [windows|linux|darwin]` for real builds; artifacts go to `build/`.
- For a compile/type check without emitting a binary, use `go vet ./cmd/frpguiapp`, or `go build -o NUL ./cmd/frpguiapp` (Windows) / `go build -o /dev/null ./cmd/frpguiapp` (POSIX). **Never** run a bare `go build ./cmd/frpguiapp`.
- If the stray file is already there, just `rm frpguiapp.exe` (it is reproducible, and `build/` still has a usable `FrpGUI.exe`).

**Lesson**
- On Windows, `go build <pkg>` without `-o` emits `<pkg-dir-name>.exe` in cwd; using it as a "compile check" leaves a leftover.
- To verify compilation, prefer `go vet` (no binary emitted) or pass an explicit `-o` to a temp/ignored location.

---

## 21. Do not bundle fonts: `go:embed` barely compresses TTF (measured font-embed cost)

**Symptom / question**
Would "bundling one font" to fix missing glyphs for rare scripts bloat the binary by how much?

**Measurement (standalone module)**
In a standalone Go module, `//go:embed` a 17.77MB Noto Sans SC variable font from this machine:
- Baseline exe: 1.60MB
- After embedding: 18.55MB, +16.96MB
- Compression ratio `delta/raw = 1.001` → **`go:embed` barely compresses TTF; the real cost ≈ the font file size.**

**Implications**
- A single font covers only one script region; bundling the whole Noto family to cover 800+ rare scripts would mean dozens of fonts (hundreds of MB) — not worth it.
- FrpGUI is ~7.75MB today: embedding Noto Sans SC variable ≈ 24.7MB, a static single-weight ≈ 15.8–17.8MB, embedding only base Latin Noto adds just +0.1–1MB.
- Embedding should be only a last-resort fallback, and prefer a static single weight (controllable size).

**What we do (adopted)**
- **Bundle no fonts at all.**
- Missing glyphs fall back automatically through Shirei's font subsystem + an app-level "font fallback chain" (16 coverage fonts enumerated: Malgun Gothic for Korean / Leelawadee UI for Thai / Microsoft JhengHei for Traditional Chinese / Yu Gothic for Japanese / Ebrima·Nyala for Ethiopic / Nirmala UI for Indic, etc. — only those actually present on the system are used).
- If a rare script still shows tofu/blank, ask the user to install the corresponding OS font (Noto Sans family / system Korean/Thai/Arabic fonts); a restart or a font-menu refresh auto-detects it — no code change or rebuild needed.
- See README "Font policy: no bundled fonts" and Pitfall #13 (font/language hot-reload design).

**Lesson**
- Before "bundling an asset", measure the embed compression ratio first; TTF/font assets embed with almost no compression, cost ≈ original file size.
- Don't blindly bundle a whole font family "to prevent missing glyphs"; prefer the system-font fallback chain.

---

## 22. Go test sources must live in the tested package's dir; don't create a top-level `test/` folder

**Symptom / question**
Wanted to move all "test-running sources" into one `test/` folder, separate from business code, for tidiness.

**Root cause / constraint**
- Go's `*_test.go` **must sit in the same directory as its package** for `go test` to find it; but `go build` **ignores** `*_test.go` automatically, so it never enters the binary.
- Therefore "same directory as source" satisfies both test discovery and clean releases — it *is* Go's official "unified location".
- Moving tests to a standalone top-level `test/` dir means either `go test ./...` can't find them, or you're forced into a separate module (messier, with its own `go.mod`).

**Our approach**
- Unified test location = inside the tested package: `cmd/frpguiapp/*_test.go` (22 files) + `tools/sbom_test.go`.
- Deleted the repo-root `test/` (it was a standalone module for the "font-embed size" measurement — a one-off verification script; leaving it around is just noise and misleads others into thinking it's the standard test location).

**Aside: verification-command pitfall**
- Run `gofmt`/`go vet`/`go test` with the **`go` on PATH**; don't mistake another language's binary path (e.g. a python interpreter path) for `go`, or the command never actually runs.
- Piping into `... | head` etc. can mask an upstream failure (the pipe succeeds) and make `&& echo "OK"` lie. To confirm a real pass, check the command's own exit code (`${PIPESTATUS[0]}` or run stages separately), not the trailing echo.

**Lesson**
- In Go, the "unified test location" is **inside the package dir**, not a separate top-level `test/`.
- If a one-off verification script is a standalone module, delete it once done; don't leave it in the repo root long-term.
- Make sure verification/test commands use the real `go` and check the real exit code — don't trust a piped echo.

---

## 23. Self-drawn file picker: Windows drive root `filepath.Dir` returns itself, cannot cross drives

**Symptom**
In the import-config dialog, when the app lives on drive D, clicking "Up" at the `D:\` root cannot return to "This PC" — you can only pick files from D:, never from C: / E:.

**Root cause**
The self-drawn file picker computed "Up" with `filepath.Dir(dir)`. On a Windows drive root, `filepath.Dir("D:\\")` returns `"D:\\"` **itself** (the drive root is treated as a volume name, and `Dir` considers it already at the top), so `parent != ioPickerDir` is forever false, locking upward navigation inside the current drive.

**Fix**
Introduced a virtual-root sentinel `ioComputerRoot = "::computer::"` plus an `isDriveRoot()` check:
- Clicking "Up" at a drive root jumps to the "This PC" virtual root, listing all available logical drives (`windowsDrives()` in `filepicker_windows.go`, enumerated via `syscall.NewLazyDLL("kernel32").GetLogicalDrives` bitmask — empty floppy/CD drives won't hang it);
- Clicking a drive in the list enters that drive's root (e.g. `C:\`, `E:\`), enabling cross-drive selection;
- At the virtual root the current-directory line shows the localized "This PC" label (`io_computer`, added to all 19 language packs); the Open/Save button is disabled there (no file to export), with a guard preventing a filename from being joined onto the sentinel path into an illegal file;
- Non-Windows platforms keep a stub in `filepicker_other.go` (drive enumeration is a Windows concept; behavior unchanged).

**Lesson**
When building "Up" navigation for a self-drawn file picker, **do not rely on `filepath.Dir` at the drive root / root directory** — above the drive root there is still the "This PC / drive list" layer, which must be modeled explicitly (virtual root + drive enumeration). Otherwise `filepath.Dir`'s "at top, return self" behavior traps you inside a single drive.

---

## 24. Import/export share the io result branch: export wrongly mutates the "loaded" config name

**Symptom**
After exporting a config, the control panel's "Loaded:" was changed to the just-exported file name, misleading the user into thinking the active config profile had been switched to the exported one.

**Root cause**
In `handlers.go`, import and export shared one result-callback branch; the export branch wrongly wrote `appState.cfgName = filepath.Base(p)`, conflating "the active loaded config name" with "the most recently exported path name". But export is "save as" and should not change the active profile.

**Fix**
Removed that `appState.cfgName = ...` line from the export branch. Export now only logs a `log_exported` entry (with the full path) and never touches `cfgName` (maintained by startup load / import / profile switch). Also dropped the now-unused `path/filepath` import.

**Lesson**
"Import = load a file and make it the active profile" and "Export = save as, without changing the active profile" have opposite semantics. When they share one result callback, **branch by action** and never mutate "current config / loaded" state inside the export branch.

---

_Last updated: 2026-08-18_
