# Contributing

Issues and pull requests are welcome. For larger changes, please open an issue
first to discuss the idea.

## Setup

You need Go (version in `go.mod`), [Bun](https://bun.sh), Node.js (only for
`svelte-check`: its TypeScript 7 content mapper is started with `node`),
[golangci-lint](https://golangci-lint.run) and [pre-commit](https://pre-commit.com).
With Nix, `nix develop` provides all of them.

```sh
pre-commit install     # once; nix develop does this for you
make                   # build web app + binary into bin/
```

The build is pure Go (`CGO_ENABLED=0`), so no C toolchain is needed.

## Development loop

Run the Go server and the Vite dev server side by side:

```sh
KAKETUS_DRIVER=fake make dev-server   # terminal 1 (drop KAKETUS_DRIVER to create real pads)
make dev-web                          # terminal 2 → http://localhost:5173 and /admin.html
```

Vite proxies `/api` and `/ws` to the Go server on port 8080 and hot-reloads the
Svelte apps. To test from a phone, open `http://<your-ip>:5173` (same WiFi).

`kaketus probe` and `evtest` are the quickest way to check device output.

## Checks

```sh
make test          # Go unit tests (fake driver; no devices created)
make test-uinput   # also creates real devices via /dev/uinput
make lint          # golangci-lint, svelte-check, prettier
make fmt           # gofmt + prettier --write
pre-commit run -a  # everything the hooks run
```

CI runs the same checks, plus `go test -race` and the uinput integration test
on a GitHub runner, and lint and tests on a Windows runner. To check Windows
code from Linux, use `GOOS=windows go vet ./...` and
`GOOS=windows golangci-lint run`; `make build-windows` produces a `.exe` to try
on a Windows machine with [ViGEmBus](docs/windows-setup.md) installed.

## Conventions

- Go: standard formatting, `golangci-lint` clean, tests next to the code.
- Web: Svelte 5 runes, TypeScript, Prettier.
- The wire format is defined twice, in `internal/protocol` and
  `web/src/lib/protocol.ts` (button order included). Change both together.
- Keep the hub free of HTTP concerns. New ways of reaching players belong in
  `internal/transport` (see [docs/architecture.md](docs/architecture.md)).
- US English in code, UI and docs.

## Releases

Pushing a `v*` tag builds Linux amd64/arm64 archives and a Windows amd64 zip,
and publishes a GitHub release (`.github/workflows/release.yml`).
