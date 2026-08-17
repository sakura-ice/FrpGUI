# FrpGUI 质量门禁 Makefile —— CI 与本地的统一命令源。
# 本地跑 `make ci` 即可复现流水线；CI 工作流也直接调用它。
# FrpGUI quality-gate Makefile — single source of truth for CI and local checks.
# Run `make ci` locally to reproduce the pipeline; CI workflows call it directly.

PKG := ./cmd/frpguiapp
GO  ?= go

# ci: 本地/CI 一键质量门禁（不含 macOS 的 cgo 交叉构建，见 build-darwin）。
# ci: one-shot quality gate for local/CI (excludes macOS cgo cross-build; see build-darwin).
.PHONY: ci
ci: fmt-check vet test build-all

# fmt-check: 任何文件未格式化即失败。
# fmt-check: fail if any file is not gofmt-clean.
.PHONY: fmt-check
fmt-check:
	@echo ">> gofmt check"
	@out=$$(gofmt -l $(PKG)); \
	if [ -n "$$out" ]; then echo "unformatted files:"; echo "$$out"; exit 1; fi

.PHONY: vet
vet:
	@echo ">> go vet"
	$(GO) vet $(PKG)

# test: 竞态检测器开启，拦数据竞争（如 netcheck 曾有的 testing 守卫竞争）；
# 同时采集覆盖率到 coverage.out（信息性，不阻断；企业级可加 -coverpkg 与阈值门槛）。
# test: race detector on (catches data races like the former netcheck guard race);
# also collects coverage into coverage.out (informational, non-blocking — enterprises may add
# -coverpkg and a threshold gate).
.PHONY: test
test:
	@echo ">> go test -race -coverprofile=coverage.out -covermode=atomic"
	$(GO) test -race -coverprofile=coverage.out -covermode=atomic $(PKG)
	@$(GO) tool cover -func=coverage.out | tail -1

# coverage: 生成本地 HTML 覆盖率报告（coverage.html），便于定位薄弱文件。
# coverage: generate a local HTML coverage report (coverage.html) to spot weak files.
.PHONY: coverage
coverage: test
	@$(GO) tool cover -html=coverage.out -o coverage.html
	@echo "coverage report -> coverage.html"

.PHONY: lint
lint:
	@echo ">> golangci-lint"
	@golangci-lint run $(PKG) || echo "golangci-lint not installed locally; CI runs it"

# govulncheck：依赖漏洞扫描。默认直接失败（不再吞掉结果）；若工具不可用则给出明确提示
# 而非静默跳过——漏洞扫描的结果必须可见。本目标刻意不纳入 `ci`，避免本地离线/零日噪声
# 阻断日常开发；但 CI 的 supply-chain 作业会运行它，并将结果作为制品上传、在发布分支上阻断。
# govulncheck: dependency vulnerability scan. Fails on findings by default (no longer swallows
# results); if the tool is unavailable it says so explicitly instead of silently skipping — the
# scan's outcome must be visible. Deliberately NOT in `ci` so offline/zero-day noise doesn't
# block daily dev; CI's supply-chain job runs it, uploads results as an artifact, and fails
# release branches on findings.
.PHONY: govulncheck
govulncheck:
	@echo ">> govulncheck"
	@$(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./...

# build-all: 纯 Go 跨平台构建（CGO_ENABLED=0，见 tools/build.go）。
# build-all: pure-Go cross builds (CGO_ENABLED=0, see tools/build.go).
.PHONY: build-all
build-all:
	$(GO) run ./tools linux
	$(GO) run ./tools windows

# build-darwin: macOS 需 CGO_ENABLED=1（cocoabackend 经 AppKit 走 cgo），仅在 Mac 上构建。
# build-darwin: macOS needs CGO_ENABLED=1 (cocoabackend uses AppKit via cgo); build only on a Mac.
.PHONY: build-darwin
build-darwin:
	$(GO) run ./tools darwin

# sbom: 生成软件物料清单（CycloneDX 1.5 JSON，无需外部工具，仅依赖 `go list`）。
# 供应链透明度：列出本模块与全部依赖模块及其版本/替换；可用于 vuln 扫描与合规归档。
# sbom: generate a Software Bill of Materials (CycloneDX 1.5 JSON, no external tooling, only
# `go list`). Supply-chain transparency: lists the main module and every dependency with version/
# replace — feeds vuln scanning and compliance archival.
.PHONY: sbom
sbom:
	@echo ">> generate SBOM"
	$(GO) run ./tools sbom sbom.json

# supply-chain: 构建 + SBOM + 校验和（本地复核 CI 的供应链步骤）。
# 校验和由 tools/build.go 在「打包时」一并生成（build/checksums.sha256，含 sbom.json），
# 此处在 SBOM 生成后调用 `go run ./tools sha256` 重算，确保 sbom.json 也纳入校验和。
# supply-chain: build + SBOM + checksums (reproduce CI's supply-chain step locally).
# Checksums are emitted by tools/build.go alongside the build (build/checksums.sha256, incl.
# sbom.json); this target re-runs it after SBOM so sbom.json is also covered.
.PHONY: supply-chain
supply-chain: build-all sbom
	@echo ">> regenerate checksums (incl. sbom.json)"
	@$(GO) run ./tools sha256
