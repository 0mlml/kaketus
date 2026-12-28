# kaketus build. Requires Go and Bun; see README.md.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
GO      ?= go
BUN     ?= bun
BIN     ?= bin/kaketus
PREFIX  ?= $(HOME)/.local

export CGO_ENABLED = 0
LDFLAGS := -s -w -X main.version=$(VERSION)
# Windows file versions must be numeric: v1.2.3-4-gabc -> 1.2.3
WINVER  := $(or $(shell echo '$(VERSION)' | sed -E 's/^v//; s/[^0-9.].*//; s/\.$$//'),0.0.0)

.PHONY: all build build-windows winres web run dev-server dev-web test test-uinput lint fmt check install install-udev clean

all: build

## build: build the web app and the kaketus binary into bin/
build: web
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/kaketus

## build-windows: cross-compile bin/kaketus.exe for 64-bit Windows
build-windows: web winres
	GOOS=windows GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/kaketus.exe ./cmd/kaketus

## winres: generate the Windows icon and version resources
winres:
	cd cmd/kaketus && $(GO) tool go-winres simply --arch amd64 --manifest cli \
		--icon ../../web/public/icon-512.png --product-name kaketus \
		--file-description "kaketus - phones as gamepads" --original-filename kaketus.exe \
		--product-version $(WINVER) --file-version $(WINVER)

web/node_modules: web/package.json web/bun.lock
	cd web && $(BUN) install --frozen-lockfile
	@touch $@

## web: build the phone and admin web apps into web/dist
web: web/node_modules
	cd web && $(BUN) run build
	@touch web/dist/.gitkeep

## run: build and run the server
run: build
	./$(BIN)

## dev-server: run the Go server from source (pair with `make dev-web`)
dev-server:
	$(GO) run ./cmd/kaketus

## dev-web: run the Vite dev server with hot reload, proxying to dev-server
dev-web: web/node_modules
	cd web && $(BUN) run dev

## test: run Go unit tests
test:
	$(GO) test ./...

## test-uinput: also create real devices through /dev/uinput
test-uinput:
	KAKETUS_UINPUT_TEST=1 $(GO) test -v ./internal/gamepad/uinput/

## lint: run golangci-lint, svelte-check and prettier
lint: web/node_modules
	golangci-lint run
	cd web && $(BUN) run check && $(BUN) run format:check

## fmt: format Go and web sources
fmt: web/node_modules
	gofmt -w cmd internal web/embed.go
	cd web && $(BUN) run format

## check: everything CI checks
check: lint test

## install: install the binary to $(PREFIX)/bin
install: build
	install -Dm755 $(BIN) $(PREFIX)/bin/kaketus

## install-udev: let logged-in users create virtual gamepads (needs sudo, once)
install-udev:
	sudo install -Dm644 deploy/70-kaketus-uinput.rules /etc/udev/rules.d/70-kaketus-uinput.rules
	sudo install -Dm644 deploy/kaketus-uinput.conf /etc/modules-load.d/kaketus-uinput.conf
	sudo modprobe uinput
	sudo udevadm control --reload-rules
	sudo udevadm trigger --name-match=uinput

clean:
	rm -rf bin web/node_modules cmd/kaketus/rsrc_windows_*.syso
	find web/dist -mindepth 1 ! -name .gitkeep -delete
