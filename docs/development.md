# Development

## Requirements

- Go 1.26+
- Node.js 22+ and npm
- Desktop builds: [Wails v3 CLI](https://v3.wails.io) `v3.1.0`
  (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`) and the
  platform prerequisites — WebView2 on Windows (preinstalled on 10/11), Xcode
  command-line tools on macOS, `libgtk-4-dev libwebkitgtk-6.0-dev` on Linux.
  `wails3 doctor` checks everything.
- Optional: [Task](https://taskfile.dev) (`wails3 task …` works too),
  [golangci-lint](https://golangci-lint.run), Docker.

## Layout

```
main.go                  desktop entry (Wails)
cmd/tactly-server        self-hosted server
cmd/mockllm              fake OpenAI-compatible model
internal/…               see docs/architecture.md
frontend/                React app (Vite); frontend/embed.go embeds dist/
build/                   Wails build assets, icons, installers
deploy/                  docker compose, Caddy, systemd examples
```

## Web workflow (fastest)

```bash
cd frontend && npm ci && npm run build && cd ..   # dist/ must exist for go build
go run ./cmd/mockllm                              # terminal 1
go run ./cmd/tactly-server -addr 127.0.0.1:8080 -no-auth -data ./data   # terminal 2
cd frontend && npm run dev                        # terminal 3 → http://127.0.0.1:9245
```

Vite proxies `/api` to `127.0.0.1:8080` (override with `TACTLY_API`).

## Desktop workflow

```bash
wails3 dev          # builds, starts Vite and the app; Go changes rebuild
wails3 build        # production build for the host OS → bin/tactly(.exe)
wails3 package      # installer/bundle for the host OS
```

During `wails3 dev` the app proxies non-API requests to the Vite dev server.
Use `TACTLY_DATA_DIR=/tmp/tactly-dev` to keep development data separate and
`TACTLY_NO_KEYRING=1` to avoid touching the OS keychain.

Icons are generated from `build/appicon.png`
(`wails3 task common:generate:icons`). After changing `build/config.yml`, run
`wails3 task common:update:build-assets`.

## Tests

```bash
go test ./...                      # unit + end-to-end tests against the mock LLM
cd frontend && npm test            # Vitest
cd frontend && npx biome check src && npx tsc --noEmit
```

Go tests never call real providers. `internal/app/app_test.go` drives the full
pipeline (streaming, candidates, repair, cancellation, screenshot import,
backup round-trip) against `internal/mockllm`.

## Adding a provider preset

Edit `internal/llm/presets.go`. If the provider speaks the OpenAI, Anthropic
or Gemini protocol nothing else is needed; `TestPresetsAreValid` validates the
entry.

## Adding a UI string

Add the key to `frontend/src/locales/zh-CN.ts` and `en.ts`, then use
`t('section.key')`. Keys are type-checked; a test enforces identical keys and
placeholders across locales.

## Database migrations

Append a SQL string to `migrations` in `internal/store/store.go`. Never edit
an existing migration.
