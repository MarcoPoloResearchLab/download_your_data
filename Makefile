GO ?= go
PLAYWRIGHT_CLI_VERSION ?= 0.1.17
TYPESCRIPT_VERSION ?= 5.9.2
CGO_ENABLED ?= 1

export CGO_ENABLED

.PHONY: test-password-merger-browser build check-frontend ci clean deploy down eval-netflix-matcher eval-prime-matcher fmt fmt-check lint publish release test test-browser test-shared-ui test-local-lifecycle test-production-artifacts up validate-instruction-screenshots validate-provider-icons validate-tool-screenshots

build:
	@mkdir -p build
	@$(GO) build -o build/download-your-data ./cmd/download-your-data

clean:
	@./scripts/clean-generated.sh "$(CURDIR)"

up: build
	@./scripts/local-server.sh up "$(abspath build/download-your-data)"

down:
	@./scripts/local-server.sh down "$(abspath build/download-your-data)"

fmt:
	gofmt -w $$(find . -name '*.go' \
		-not -path './build/*' \
		-not -path './.tidy-folder-snapshots/*')

fmt-check:
	@test -z "$$(gofmt -l $$(find . -name '*.go' \
		-not -path './build/*' \
		-not -path './.tidy-folder-snapshots/*'))" || \
		{ echo "Go files require formatting; run make fmt"; exit 1; }

lint:
	$(GO) vet ./...
	$(GO) tool staticcheck ./...
	$(GO) tool ineffassign ./...

check-frontend:
	npx --yes --package "typescript@$(TYPESCRIPT_VERSION)" tsc \
		--allowJs --checkJs --noEmit --target ES2023 --module ES2022 \
		--moduleResolution bundler --lib ES2023,DOM \
		frontend/application/auth-lifecycle.js \
		frontend/application/app.js \
		frontend/application/api.js \
		frontend/application/charts.js \
		frontend/application/media-charts.js \
		frontend/application/dom.js \
		frontend/application/provider-links.js \
		frontend/application/routing.js \
		frontend/application/media-workspace.js \
		frontend/application/media-copy.js \
		frontend/tools/google-authenticator/tool.js \
		frontend/tools/password-merger/core.js \
		frontend/tools/password-merger/tool.js
	node --check scripts/browser-smoke.playwright.js
	node --check scripts/password-merger-browser.playwright.js
	node --check scripts/netflix-browser-workspace.playwright.js
	node --check scripts/media-browser-workspace.playwright.js
	node --check scripts/media-browser-regressions.playwright.js
	node --check scripts/shared-ui-auth.playwright.js
	node --input-type=module --check < scripts/shared-ui-boundary.js
	node --check scripts/render-shared-ui-boundary.mjs

test: test-installed-gateway
	$(GO) test ./...

test-local-lifecycle: build
	./scripts/test-local-lifecycle.sh ./scripts/local-server.sh "$(abspath build/download-your-data)"

eval-netflix-matcher:
	$(GO) test ./internal/providers/netflix -run '^TestMatcherEvaluationGate$$' -count=1 -v

eval-prime-matcher:
	$(GO) test ./internal/httpapi -run '^TestPrimeMatcherEvaluationGate$$' -count=1 -v

test-shared-ui:
	DOWNLOAD_YOUR_DATA_RUN_BROWSER_CONTRACT=1 PLAYWRIGHT_CLI_VERSION=$(PLAYWRIGHT_CLI_VERSION) $(GO) test ./internal/httpapi -run '^TestSharedUI' -count=1 -v

test-password-merger-browser: build
	PLAYWRIGHT_CLI_VERSION=$(PLAYWRIGHT_CLI_VERSION) bash ./scripts/password-merger-browser.sh ./build/download-your-data

test-browser: build test-shared-ui test-password-merger-browser
	PLAYWRIGHT_CLI_VERSION=$(PLAYWRIGHT_CLI_VERSION) ./scripts/browser-smoke.sh ./build/download-your-data
	DOWNLOAD_YOUR_DATA_RUN_BROWSER_CONTRACT=1 \
		PLAYWRIGHT_CLI_VERSION=$(PLAYWRIGHT_CLI_VERSION) \
		$(GO) test ./internal/httpapi -run '^Test(Netflix|Media)BrowserWorkspaceContract$$' -count=1

test-production-artifacts:
	./scripts/test-production-artifacts.sh

validate-instruction-screenshots:
	$(GO) test ./frontend -run '^TestInstructionScreenshotContract$$' -count=1

validate-provider-icons:
	$(GO) test ./frontend -run '^TestProviderIconContract$$' -count=1

validate-tool-screenshots:
	$(GO) test ./frontend -run '^TestToolScreenshotContract$$' -count=1

FWD_EXECUTABLE ?= fwd

.PHONY: validate
validate:
	@"$(FWD_EXECUTABLE)" app-validate --app-root "$(CURDIR)" </dev/null

release publish deploy:
	@set -eu; \
	exec </dev/null; export CI=1; \
	application_root="$$(git rev-parse --show-toplevel)"; \
	if ! command -v "$(FWD_EXECUTABLE)" >/dev/null 2>&1; then \
		printf 'Gateway runtime is unavailable: %s. Install a released runtime and add its command directory to PATH.\n' \
			"$(FWD_EXECUTABLE)" >&2; \
		exit 2; \
	fi; \
	exec "$(FWD_EXECUTABLE)" "$@" --app-root "$${application_root}"

.PHONY: test-installed-gateway
test-installed-gateway:
	bash tests/installed-gateway.sh

ci: test-installed-gateway fmt-check lint check-frontend eval-netflix-matcher eval-prime-matcher test test-local-lifecycle validate-instruction-screenshots validate-provider-icons validate-tool-screenshots test-production-artifacts test-browser
