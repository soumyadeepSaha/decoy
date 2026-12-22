GO ?= go
VERSION ?= 0.1.0

.PHONY: all test wasm site cli zip train eval e2e

all: test wasm cli

test:
	$(GO) vet ./... && $(GO) test ./...

# The browser engine. Its output is committed so the extension loads without Go.
wasm:
	GOOS=js GOARCH=wasm $(GO) build -trimpath -buildvcs=false -ldflags "-s -w" -o extension/engine.wasm ./cmd/decoy-wasm
	cp "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" extension/wasm_exec.js
	cp extension/engine.wasm extension/wasm_exec.js docs/

cli:
	$(GO) build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o decoy ./cmd/decoy

zip: wasm
	rm -f decoy-extension.zip && cd extension && zip -qr ../decoy-extension.zip . -x '.*'

train:
	train/fetch.sh && $(GO) run ./cmd/decoy-train

eval:
	$(GO) run ./cmd/decoy-train -eval

e2e: wasm
	cd e2e && npm ci && node run.mjs
