# Contributing to Tactly / 贡献指南

Thanks for helping! 中文或英文提交 Issue / PR 都可以。

## Ways to help

- **Styles & prompts** — new built-in styles (`internal/prompt/templates/styles/*.md`)
  or improvements to the core prompts. Please include before/after examples.
- **Translations** — add or polish strings in `frontend/src/locales/`.
  `npm test` fails if a key or placeholder is missing in any locale.
- **Providers** — presets in `internal/llm/presets.go`, or fixes for gateways
  that deviate from the OpenAI protocol.
- **Bugs & UX** — anything in the issue tracker labelled `good first issue`.

## Setup

Requirements: Go 1.26+, Node.js 22+, and for the desktop app the
[Wails v3 CLI](https://v3.wails.io) (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`).

```bash
cd frontend && npm ci && npm run build && cd ..
go run ./cmd/mockllm &          # deterministic fake model, no API key needed
go run ./cmd/tactly-server -addr 127.0.0.1:8080 -no-auth -data ./data
cd frontend && npm run dev       # http://127.0.0.1:9245 with hot reload
```

In Tactly, add an “OpenAI compatible” provider with base URL
`http://127.0.0.1:11435/v1`, any key and the model `mock-chat`.

See [docs/development.md](docs/development.md) for the project layout and
desktop workflow.

## Before opening a PR

```bash
go vet ./... && go test ./...
cd frontend && npx biome check src && npx tsc --noEmit && npm test
```

- Keep PRs focused; describe *why* as well as *what*.
- Add or update tests for behaviour changes (Go table tests, Vitest for UI logic).
- User-facing strings go through `useT()` and exist in **both** locales.
- Never commit API keys, databases (`*.db`) or real conversations — redact
  screenshots and logs.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/)
  (`feat:`, `fix:`, `docs:`, …).

## Prompt changes

Prompts are product behaviour. When changing `internal/prompt/templates`:

1. Keep the safety, privacy and boundary rules intact (see `core/security.md`).
2. Run `go test ./internal/prompt ./internal/guard`.
3. Try the change against at least one real model and describe the results.

## Releases

Maintainers tag `vX.Y.Z`; the release workflow builds desktop packages, server
binaries and the multi-arch Docker image, then drafts a GitHub release.

By contributing you agree that your contributions are licensed under the MIT
License.
