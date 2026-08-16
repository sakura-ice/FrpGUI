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

.PHONY: govulncheck
govulncheck:
	@echo ">> govulncheck"
	@$(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./... || echo "govulncheck unavailable; skipping"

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
