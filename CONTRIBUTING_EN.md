# Contributing

Thank you for considering contributing to **FrpGUI**. This file explains the complete collaboration flow from environment setup to merge, so any developer can build, test, and submit well-formatted changes locally without friction.

## 1. Environment Requirements

| Tool | Version | Notes |
|---|---|---|
| Go | 1.25+ | see the `go` directive in `go.mod` (currently `go 1.25.0`); CI uses 1.26 |
| Git | any recent version | for clone/commit |
| (macOS build only) | Xcode Command Line Tools / clang | `cocoabackend` goes through AppKit via cgo, requires `CGO_ENABLED=1` and building on a Mac |
| (optional locally) | `golangci-lint` / `govulncheck` | can install locally; CI runs them; missing locally only warns, does not block |

Windows / Linux can both build as a pure-Go single binary (`CGO_ENABLED=0`); **macOS builds can only be done on a Mac** — this repo does not provide macOS cross-compiled artifacts.

## 2. Get & Build

```bash
git clone <repo-url> FrpGUI
cd FrpGUI

# Local one-shot quality gate (matches CI): gofmt check + vet + race tests + cross-platform build
make ci

# Build only (recommended to use the unified script, which auto-handles CGO / windowsgui, output to build/<platform>-amd64/)
go run ./tools linux      # -> build/linux-amd64/FrpGUI
go run ./tools windows    # -> build/windows-amd64/FrpGUI.exe
go run ./tools darwin     # macOS host only (outputs build/darwin-amd64/FrpGUI)

# Equivalent to Makefile's build-all (linux + windows)
make build-all
```

> Manual `go build` is also supported, but the windowed app needs `-H windowsgui` (Windows):
> `go build -ldflags="-s -w -H windowsgui" -o FrpGUI.exe ./cmd/frpguiapp`

## 3. Local Verification

```bash
make fmt-check     # gofmt -l, fails on any unformatted file
make vet           # go vet ./cmd/frpguiapp
make test          # go test -race -coverprofile=coverage.out -covermode=atomic
make coverage      # generate coverage.html local report
make lint          # golangci-lint (prompts if not installed locally)
make govulncheck   # govulncheck ./... (skips if not installed locally)
```

**Please ensure `make ci` is fully green before submitting.** CI (GitHub Actions + Gitee CI dual pipelines) re-runs the same gates; any failure blocks the merge.

## 4. Code Style & Conventions

- **Formatting**: all `.go` files must pass `gofmt`. No stray blank lines at the end of functions/files.
- **Comments**: public types/functions get bilingual comments (Chinese primary, English supplementary); private implementations as needed; update comments when changing behavior.
- **Package structure**: all source under `cmd/frpguiapp/`, `package main`, split into multiple files in the same package by responsibility (`main` / `state` / `panels` / `handlers` / `widgets` / `config` / `lang` / `process*` / `prefs` / `integrity` / `clear_creds` / `crash` / `diagnostics` / `confirm`). Do not add business source at the repo root.
- **Concurrency contract**: whole-replacement of `appState.cfg` goes through `putConfig()`; cross-thread snapshot reads go through `getConfig()`; single-writer invariant — all in-place field mutations must be on the GUI main thread (render/button callback), background goroutines may only read snapshots or exit. New background goroutines must be wrapped with `defer recoverPanic(...)` to avoid taking down the GUI.
- **Error handling**: recoverable errors are surfaced to the log panel via `pushAppLogErr` / `pushAppLog`; do not swallow errors, nor throw unhandled crashes at users (crashes are written to disk by `crash.go`).
- **Sensitive data**: token / password / SK / HTTPPwd / GroupKey and similar fields must go through `redactConfig` redaction wherever displayed or exported (diagnostic package, logs); new secret fields must be added to the redaction allowlist. **Do not** commit `profiles/` (plaintext tokens) to the repo (excluded by `.gitignore`).

## 5. Extension: Language Packs & Themes

- **Language packs**: place key-value pairs in `lang/<code>.toml` to take effect; the menu is generated dynamically by `enumerateLangs()`, no code change needed. New UI text goes through `T()`, with lowercase snake_case key names (e.g. `tool_export_diag`). Packs other than Chinese/English use English as the fallback copy and can be improved over time.
- **Themes**: `theme/<name>.toml` only needs to declare `hue` / `sat` and optional `dark_accent_l`; the 25 semantic roles are auto-derived by the program from HSL; `minimal` (light) and `dark` (dark) are hard-coded fallbacks that remain usable even if all theme files are deleted.

## 6. Commit & PR Flow

1. Branch a feature branch off `dev`: `git switch -c feat/xxx dev`.
2. Keep commits atomic and messages clear. Commit message suggestions:
   - Briefly state the intent of the change (Chinese or English is fine), optionally with a "root cause / fix / verification" three-part structure when needed.
   - For changes touching security/crashes/concurrency, be sure to state the test coverage.
3. Push the branch and open a PR to `dev` (the main branch is `dev`; merge to `main`/`release` only at release time).
4. The PR description should include: purpose, impact, how to verify (commands or screenshots).
5. Pass all CI gates; UI-related changes should ideally attach screenshots.
6. Merge strategy: squash or rebase, keeping `dev` history linear and readable.

## 7. Code of Conduct

- Respectful, pragmatic, and issue-focused.
- **Do not** describe vulnerability details in public issues; use the private disclosure channel in [SECURITY_EN.md](SECURITY_EN.md).

---

For more detailed architecture and design contracts see [docs/ARCHITECTURE_EN.md](docs/ARCHITECTURE_EN.md); release process see [docs/RELEASE_EN.md](docs/RELEASE_EN.md).
