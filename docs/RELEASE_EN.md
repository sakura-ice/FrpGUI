# Release Process

This file describes FrpGUI's standard process from version number to multi-platform release, ensuring each release is reproducible, auditable, and signable.

## 1. Version Numbering (Semantic Versioning)

Use `vMAJOR.MINOR.PATCH`:

- **MAJOR**: incompatible architecture/protocol changes (e.g. breaking config-format changes).
- **MINOR**: backward-compatible feature additions (e.g. new proxy types, new tool-page capabilities).
- **PATCH**: backward-compatible bug fixes (e.g. bug fixes, dependency security updates).

Pre-release example: `v1.1.0-rc.1`. The current mainline version is at the top of the README.

## 2. Pre-release Checklist

```bash
# 1) Switch to dev and ensure it is synced with the remote, with a clean working tree
git switch dev && git pull --ff-only

# 2) Full gate (must be fully green, matching CI)
make ci

# 3) Build artifacts + SBOM + checksums (locally review the supply-chain steps)
make supply-chain        # -> build/linux-amd64/FrpGUI, build/windows-amd64/FrpGUI.exe, sbom.json, checksums.sha256

# 4) Cross-platform builds (including macOS, Mac host only)
make build-all           # linux + windows
make build-darwin        # macOS (must run on a Mac)
```

- Confirm `coverage` shows no significant regression (`make coverage` to inspect weak files).
- Confirm `profiles/`, `frpc.toml` (except the root example), `logs/`, `settings.json`, etc. are not accidentally committed (excluded by `.gitignore`).

## 3. Tagging & Build Artifacts

```bash
# First merge the release commit on dev, then switch to the release commit and make an annotated tag
git tag -a v1.1.0 -m "FrpGUI v1.1.0: <one-line highlight>"
git push origin v1.1.0

# Trigger CI's release flow (or manually build the darwin artifact on a Mac and fill it in)
```

Annotated tags (`-a`) are recommended, with the message describing this release's highlights; CI's `release`/`supply-chain` tasks should be bound to the `tag` event to produce artifacts automatically.

## 4. Build Artifacts & Verification

| Platform | Artifact | Notes |
|---|---|---|
| Windows | `FrpGUI.exe` | `CGO_ENABLED=0`, `-H windowsgui`, single binary |
| Linux | `FrpGUI` | `CGO_ENABLED=0`, single binary |
| macOS | `FrpGUI` (.app or binary) | `CGO_ENABLED=1`, requires Mac + clang, cgo (cocoabackend) |

Each artifact ships with:

- `sbom.json`: CycloneDX 1.5 bill of materials (`make sbom`).
- `checksums.sha256`: `sha256sum` checksums (`make supply-chain` generates).
- (Optional) signature files, see below.

## 5. Signing (placeholder, enable once CI secrets are ready)

Real signing requires certificate/key secrets configured at the repo/org level before enabling. The pipeline (the `supply-chain` task in `.github` / `.gitee` workflows) already reserves commented-out steps:

- **Windows — Authenticode**: sign `FrpGUI.exe` with a code-signing certificate; a timestamp service (RFC 3161) is recommended to avoid expiry after the certificate lapses.
- **macOS — Notarization**: after `codesign`, upload to Apple notarization, staple the ticket back with `stapler`; requires an Apple Developer account and `notarytool`.
- **Linux — GPG**: `gpg --detach-sign` to generate `.sig`; distribute the public key via the project release page / key server.

> Locally (no certificate/account) we only produce unsigned artifacts + SBOM + checksums; signing steps are commented out by default to avoid CI failures.

## 6. Release & Sync

1. On **GitHub Releases**, create a release based on the tag, upload the three-platform artifacts + `sbom.json` + `checksums.sha256` + (if any) signature files; write Release Notes grouped by "Added / Fixed / Known Issues".
2. **Gitee sync**: mirror the tag and Release notes to the domestic mirror repo so domestic users can download easily.
3. Update the version number and highlights at the top of the README.
4. For significant security fixes, credit the reporter in [SECURITY_EN.md](SECURITY_EN.md) and label the Release Notes with `Security`.

## 7. Rollback

- After a release, if a serious regression is found: back-merge the fix from `dev` and cut a `PATCH` tag; if necessary, mark "not recommended" on the Release page and pin the previous stable version.
- Do not forcibly delete already-published artifacts; guide users via clear optional-upgrade prompts.

---

The only command source for release scripts and gates is the repo-root `Makefile` and `tools/build.go`; do not let commands drift between docs and CI.
