# Architecture & Design Contracts

This document records FrpGUI's module layout and key design contracts, so future maintainers can quickly build a mental model and avoid regressions caused by misusing global state or bypassing contracts.

## 1. General Positioning

FrpGUI is a **graphical front-end for frpc (the frp intranet-penetration client)**: it does not implement penetration logic itself; it only handles configuration management, the frpc subprocess lifecycle, status display, and diagnostics. It is a single-binary cross-platform app (Windows / macOS / Linux), built with Go + [Shirei](https://pkg.go.dev/go.hasen.dev/shirei) (IMGUI) immediate-mode GUI.

## 2. Module Layout

All business source lives in `cmd/frpguiapp/`, `package main`, split into multiple files in the same package by responsibility (no sub-packages, so the immediate-mode GUI can share state and UI primitives easily):

| File | Responsibility |
|---|---|
| `main.go` | Entry point, single-instance lock, frame-loop `recover` guard, process-level panic capture |
| `state.go` | Global state `appState`, config accessor contract (`getConfig`/`putConfig`/`cfgMu`), buffer refill |
| `panels.go` | Top tabs (Server / Proxies / Tools / Logs) and each page's rendering |
| `handlers.go` | Button/IO triggers and import/export flows |
| `widgets.go` | Reusable UI primitives (buttons, forms, collapsibles, etc.) |
| `config.go` | `Config` / `Proxy` models, `MarshalTOML`/`UnmarshalTOML`, round-trip persistence |
| `profiles.go` | Multi-config profiles (presets): create/delete/modify/switch |
| `prefs.go` | Preferences (`Lang`/`Font`/`ActiveProfile`) persistence |
| `lang.go` + `lang/*.toml` | Dynamically enumerated multilingual packs |
| `theme*.go` + `theme/*.toml` | A single "theme" dimension (each theme carries its own light/dark intent) and HSL semantic-role derivation |
| `process.go` | frpc subprocess management (start/stop/log pump); goroutines wrapped by `recoverPanic` |
| `netcheck.go` | Background connectivity/latency test; uses `getConfig()` snapshot to avoid races |
| `integrity.go` | frpc binary SHA256 integrity check |
| `clear_creds.go` | Clear sensitive fields in a profile |
| `crash.go` | Uncaught panic to disk + `recoverPanic` guard |
| `diagnostics.go` | Export diagnostic zip (redacted) + `redactConfig` redaction allowlist |
| `confirm.go` | Generic second-confirmation modal |
| `filepicker.go` | Hand-drawn IMGUI file picker (import/export/diag, three kinds) |
| `tools/build.go` `tools/sbom.go` | Cross-platform build script + SBOM generator (separate `tools` package) |

All source is `package main`, concentrated in `cmd/frpguiapp/`; `tools/` holds cross-platform build and SBOM scripts; root runtime assets are `lang/`, `theme/`, `frpc.example.toml`; build artifacts land in `build/<platform>-amd64/` (emitted by `tools/build.go`) and are excluded by the `build/` rule in `.gitignore` (the frpc binary is shipped by the deployer and is not committed).

## 3. Concurrency Safety Contract (most important)

`appState.cfg` (`Config`) is shared state that both background goroutines (network tests, frpc pump/waiter) and the GUI main thread (rendering, button callbacks) may touch. The contract:

- **Whole-replacement** goes through `putConfig(cfg)`; **cross-thread snapshot reads** go through `getConfig()`; both are guarded by `cfgMu sync.RWMutex`.
- **Single-writer invariant**: all in-place field mutations (e.g. `appState.cfgName = ...`, `c.ServerPort = ...`) **must happen on the GUI main thread** (inside a render frame or button callback), where they are naturally serialized; background goroutines **may only call `getConfig()` to take an immutable snapshot — never hold or mutate `appState.cfg`**.
- **The snapshot is a shallow copy**: `getConfig()` returns a value copy of `appState.cfg`, but the `Proxies` slice and maps like `PluginParams` / `Metadatas` still **share their underlying storage** with the main struct. Thus the snapshot only guarantees "top-level fields are independent"; the caller must treat the snapshot as **read-only** — do not mutate nested proxy/plugin params in a background goroutine (that races with the main thread's in-place mutations), and do not hold the snapshot across main-thread mutations. All current snapshot consumers (netcheck reading the address, diagnostics reading config) use the snapshot once on the main thread, so there is no real race today; if a future "background read + main-thread in-place nested-set mutation" pattern appears, switch to a deep copy or go through `putConfig`.
- Starting frpc, `SwitchProfile`, `LoadConfig`, and importing config all submit the new config via `putConfig`.
- This contract is guarded by tests (`cfg_test.go`): `TestConfigAccessor` repeatedly reads/writes concurrently with no race.

> Historical lesson: early `netcheck.go` read `appState.cfg.ServerAddr` directly inside a background goroutine and tripped the race detector; switching to "copy the address on the main thread, then pass by value to the goroutine" or a `getConfig()` snapshot eliminated it.

## 4. Serialization Contract (a real pitfall encountered)

`config.go` customizes `Config.MarshalTOML` / `(*Config).UnmarshalTOML` and `Proxy.MarshalTOML` / `UnmarshalTOML`, to flatten each proxy's `plugin_<key>`, emit only non-empty fields, and guarantee lossless TOML round-trips. Key points:

- **go-toml v2 does NOT** automatically call `Proxy.MarshalTOML` for elements of a `[]Proxy` slice, nor does it **automatically dispatch** to `Config.UnmarshalTOML` for the top-level target.
- Therefore `SaveConfig` / `LoadConfig` **must explicitly call** `cfg.MarshalTOML()` / `c.UnmarshalTOML(data)`; relying on go-toml's default dispatch silently **drops** frpc plugin params (`localPath`, HTTP auth, etc.) — this was a real bug found and fixed by unit tests (`config_test.go`) in Phase 2.
- When adding a new public `Config` field, you must **synchronously** update the `wireConfig` mirror struct (with `omitempty`), otherwise that field will not be serialized.

## 5. i18n Mechanism

- Language packs = `lang/<code>.toml`, **drop-in** (just add the file); the menu is generated dynamically by `enumerateLangs()`, no code change needed.
- `T(key)` returns the current language's value; a missing key falls back to English (`en`), then to the key name itself (never blank).
- Adding UI text: add the key to all 16 language packs (non-Chinese/English packs fall back to English and can be improved later). Key names are lowercase snake_case.

## 6. Theme Mechanism

- **A single "theme" dimension (no separate mode)**: each theme carries its own light/dark intent — `minimal`/blue/green/pink/orange/coffee/mint are 7 light themes (macaron pastel background + black text), and `dark` is the only neutral-gray dark theme (low-brightness background + white text); colored themes are light-only (they look poor in dark, so dark is not offered for them), with the standalone `dark` meeting the dark-mode need. `minimal`/`dark` are hard-coded fallbacks that are always available; `theme/*.toml` extends colored light themes (drop-in).
- Roles are automatically derived from `HSL` (via Shirei `BackgroundVec`) by `hue`/`sat` into 25 semantic UI roles, no per-field hand-writing; the target look is macaron pastel.

## 7. Resilience / Observability

- **Crash observability**: uncaught panics (frame loop, `main` startup, background goroutines) are written to `logs/crash-<ts>-<seq>.log` (with build info and full stack); the filename carries an in-process sequence number so simultaneous crashes within the same millisecond do not overwrite each other. Background goroutines are caught by `recoverPanic` and written to disk without taking down the GUI.
- **Diagnostic redaction**: `redactConfig` masks `Auth.Token`/`OidcClientSecret`/`Admin.Pwd` plus a proxy's `SK`/`HTTPPwd`/`GroupKey`, and also masks keys in `PluginParams` matching the credential pattern (decided by `isSecretParamKey`), without altering the original file; new secret fields must be added to the `isSecretParamKey` allowlist (export redaction and credential clearing share the same decision).

## 8. Deferred High-Risk Evolutions (recorded here, not the current plan)

The following two items are "architecture evolution" scope, but because they would largely rewrite the now-stable UI/state layer, they are **deliberately deferred** until there is sufficient test coverage and clear benefit:

1. **Converge global mutable state**: converge `appState`'s fields into smaller, immutable, domain-grouped sub-states to further reduce misuse risk. We have already isolated the highest-risk `cfg` via `cfgMu` + accessor contracts, greatly improving the benefit/risk ratio.
2. **Schema-driven form generation**: replace hand-written IMGUI proxy/server forms with structured-schema-driven generation to reduce duplicate code. This refactoring covers most of `panels.go`'s rendering logic and has a large regression surface; it must wait until an end-to-end UI test base is in place before starting.

---

For more specific collaboration details see [CONTRIBUTING_EN.md](../CONTRIBUTING_EN.md), security disclosure see [SECURITY_EN.md](../SECURITY_EN.md), release process see [RELEASE_EN.md](RELEASE_EN.md).
