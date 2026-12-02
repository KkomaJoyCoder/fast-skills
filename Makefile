GO := ./scripts/go
UPDATE_KEY_FILE ?= $(HOME)/Library/Application Support/mygo/update-keys/mygo-update.key

.PHONY: bootstrap dev cli cross-cli build release cross-build test check e2e smoke

bootstrap:
	python3 scripts/bootstrap-go.py

dev:
	$(GO) run .

cli:
	$(GO) build -trimpath -o build/fast-skills ./cmd/fast-skills

build: cli
	$(GO) run ./cmd/icon
	@if [ -n "$$MYGO_UPDATER_PRIVATE_KEY" ]; then \
		GOFLAGS=-tags=mygo_nowebview $(GO) tool mygo build; \
	elif [ -f "$(UPDATE_KEY_FILE)" ]; then \
		MYGO_UPDATER_PRIVATE_KEY="$$(cat "$(UPDATE_KEY_FILE)")" GOFLAGS=-tags=mygo_nowebview $(GO) tool mygo build; \
	else \
		GOFLAGS=-tags=mygo_nowebview $(GO) tool mygo build; \
	fi

release: cli
	$(GO) run ./cmd/icon
	MYGO_UPDATER_PRIVATE_KEY="$${MYGO_UPDATER_PRIVATE_KEY:-$$(cat "$(UPDATE_KEY_FILE)")}" GOFLAGS=-tags=mygo_nowebview $(GO) tool mygo build -upload

cross-cli:
	set -e; for task_platform in darwin/arm64 darwin/amd64 windows/amd64 linux/amd64; do \
		task_os=$${task_platform%/*}; task_arch=$${task_platform#*/}; task_suffix=; \
		if [ "$$task_os" = windows ]; then task_suffix=.exe; fi; \
		GOOS=$$task_os GOARCH=$$task_arch CGO_ENABLED=0 $(GO) build -trimpath -o "build/cli/$$task_os-$$task_arch/fast-skills$$task_suffix" ./cmd/fast-skills; \
	done

cross-build: cli cross-cli
	$(GO) run ./cmd/icon
	GOFLAGS=-tags=mygo_nowebview $(GO) tool mygo build -platform darwin/universal,windows/amd64,linux/amd64 -skip-installer

test:
	$(GO) test ./...

check:
	test -z "$$($(GO) fmt ./...)"
	$(GO) vet ./...
	$(GO) test -race ./...

e2e:
	$(GO) build -tags e2e -o .artifacts/fast-skills-e2e .
	$(GO) build -o .artifacts/fast-skills ./cmd/fast-skills
	python3 scripts/native-e2e.py

smoke:
	python3 scripts/package-smoke.py
