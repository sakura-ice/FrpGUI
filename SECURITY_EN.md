# Security Policy

This file explains FrpGUI's security support scope, vulnerability disclosure channels, and the project's own security practices around supply chain and user data.

## 1. Supported Versions

| Version | Security-supported? |
|---|---|
| The latest release tag on the `dev` mainline (e.g. `v1.x`) | actively fixed |
| Earlier release tags | backported only for major vulnerabilities; recommend upgrading to the latest |
| Unreleased intermediate `dev` commits | follow the latest release tag; not maintained separately |

## 2. Reporting a Vulnerability

**Do not describe vulnerability details in public issues or PRs.** Report privately through any of the following channels:

- **GitHub Security Advisories**: open a private security advisory in this repo (recommended, facilitates coordinated fix and CVE application).
- **Email**: security@ (the maintainer's email, see the README author info). If no usable security email is available, use GitHub Security Advisories instead.

Please include in your report as much as possible:

1. Vulnerability type and affected version / commit.
2. Reproduction steps (minimal reproduction preferred).
3. Impact assessment (confidentiality / integrity / availability).
4. Optional: fix suggestion.

We will:

- Acknowledge receipt within **72 hours**;
- Coordinate the fix and a **responsible-disclosure** timeline with the reporter (by default public after the fix is released, or on a mutually agreed date);
- Credit effective and important reports in the release notes (unless the reporter requests anonymity).

## 3. Scope

**In scope for this project**:

- Security flaws in FrpGUI's own config read/write, process management, UI, update/diagnostics, credential handling, and build/signing flows.
- Security guidance errors in the scripts shipped with the repo (`tools/`) and in the docs.

**Out of scope (please report upstream)**:

- **Vulnerabilities in frp / frpc itself**: report to [fatedier/frp](https://github.com/fatedier/frp) officially. FrpGUI is only a graphical front-end for frpc and does not modify its binary.
- Vulnerabilities in the OS, Go runtime, Shirei (GUI framework), and other third-party dependencies: go through their respective channels; this project runs `govulncheck` in CI and follows up with upgrades.

## 4. Supply Chain & Signing

- **Integrity verification**:
  - At startup (before launching frpc), if a `frpc.sha256` baseline file exists in the same directory, it is compared against the frpc binary's actual hash; mismatch only warns, does not block (allowing users to update frpc themselves). The tool page's "Security" group provides a "Verify frpc integrity" button to view the SHA256 and conclusion.
  - The baseline file is shipped by the deployer alongside frpc; this repo does not bundle the frpc binary (existing convention).
- **Build-artifact signing (placeholder)**: real signing requires CI secrets to be ready —
  - Windows: Authenticode (code-signing certificate).
  - macOS: Apple Notarization (requires a developer account).
  - Linux: GPG detached signature.
  - The current pipeline (the `supply-chain` task in `.github` / `.gitee` workflows) has landed the "build + SBOM + sha256sum checksums + artifact upload" framework; signing steps are kept as comments, to be uncommented and enabled once certificates/accounts are in place.
- **SBOM**: `make sbom` generates CycloneDX 1.5 JSON (covering this module and all dependency modules with their versions/replacements), for vulnerability scanning and compliance archiving.

## 5. User Data Handling

- **Credential isolation**: all preset configs (including plaintext credentials like `token` / password / SK) are stored in `profiles/`, excluded by `.gitignore`, and **must never be committed**.
- **Clear credentials**: the tool page's "Security" group provides "Clear current profile credentials / Clear all profile credentials", which only empties sensitive fields and keeps the config structure; destructive operations go through a second-confirmation modal.
- **Diagnostic export redaction**: "Export diagnostic info" packages logs, build info, and config, but fields like `token` / `secret` / `password` / `SK` are masked for display by `redactConfig`, **without altering the original file**.
- **Crash logs**: uncaught panics are written to `logs/crash-*.log` (with stack and build info), and **contain no user credentials** — crash logs record only the config key structure and runtime context, never values like tokens.

---

If you find any security issue, please prefer the private disclosure channel in Section 2. Thank you for your responsible disclosure.
