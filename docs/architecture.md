# Architecture

Tactly is one Go core with two shells and one React frontend.

```
frontend/ (React 19, TypeScript, Tailwind v4, Radix UI, zustand)
   │  fetch('/api/…')  + streaming (SSE on the web, Wails events on desktop)
   ▼
internal/api        JSON HTTP API, auth (server), CSRF guard, SPA static files
   ▼
internal/app        use cases: generate, contacts, styles, learning, backup …
   ├── internal/prompt    prompt builder + Markdown templates (styles, rules)
   ├── internal/guard     output guard + single constrained repair
   ├── internal/llm       OpenAI-compatible, Anthropic, Gemini clients, presets
   ├── internal/learning  voice samples, ranking, LLM distillation
   ├── internal/store     SQLite (modernc, no CGO), migrations, snapshots
   ├── internal/backup    .tactly files (scrypt + AES-256-GCM)
   └── internal/secrets   AES-GCM sealer, OS keychain / key file master key

main.go                Wails v3 desktop shell (mounts internal/api in the webview)
cmd/tactly-server      self-hosted HTTP server (pure Go, embeds frontend/dist)
cmd/mockllm            deterministic fake LLM for development and tests
```

## One API, two transports

The desktop app does **not** use Wails bindings. The same `http.Handler`
serves the JSON API in both shells:

- **Desktop** — the handler is the Wails asset handler, so `fetch('/api/…')`
  from the webview is answered in-process; no TCP port is opened. Because the
  WebView2 asset server cannot stream responses on Windows, generation
  progress is pushed through `app.Event.Emit("tactly:generate", event)` while
  the `POST /api/generate` request returns the final result.
- **Server** — the handler runs on `net/http`. `POST /api/generate` with
  `Accept: text/event-stream` streams Server-Sent Events.

`frontend/src/lib/platform.ts` hides the difference behind `streamGenerate()`.

## Generation pipeline

1. **Prepare** (`internal/app/generate.go`): resolve the contact, style,
   length and language; persist the new input message (so failures can be
   retried with `sourceMessageID`); load the conversation history within the
   context budget.
2. **Voice** (`internal/learning`): when enabled, add the distilled global and
   per-contact profiles plus the 3 most similar adopted edits.
3. **Prompt** (`internal/prompt`): build provider-neutral messages. The reply
   mode uses the native chat shape (their messages → `user`, mine →
   `assistant`); polish/opener/repair use a JSON task payload. All user data
   is JSON-escaped and declared untrusted.
4. **Stream** N candidates in parallel (`internal/llm`), filtering `<think>`
   blocks from reasoning models.
5. **Guard** (`internal/guard`): mechanical clean-up, structural checks and
   request-aware privacy/role checks. Problems trigger exactly one repair
   call; a second failure is rejected (`output_rejected`), except overlong
   text which is truncated at a sentence boundary.
6. **Persist** the output message with all candidates, generation metadata
   and token usage.

Analysis mode skips steps 4–5 and parses a JSON analysis instead.

## Data model

SQLite tables (`internal/store/store.go`):

| table | content |
|---|---|
| `kv` | settings, profile, server auth state |
| `providers` | provider configs; `api_key` sealed with AES-GCM |
| `contacts` | indexed name/pinned + JSON profile |
| `styles` | custom styles |
| `messages` | per-contact timeline (`contact_id = ''` is quick chat); role `them`, `me`, `draft`, `intent` or `analysis`; candidates and generation metadata in `extra` JSON |
| `learning_samples`, `voice_profiles` | voice learning |

Schema changes are appended to `migrations` and applied on start
(`PRAGMA user_version`).

## Frontend

- `src/lib/api.ts` — typed API client and error envelope (`ApiError.code`)
- `src/lib/i18n.ts` — tiny typed i18n; `zh-CN` is the reference locale and
  `en` must match it (enforced by a test)
- `src/stores/app.ts` — bootstrap data (settings, providers, styles, contacts)
- `src/features/*` — chat, contacts, styles, settings, onboarding, auth, search
- `src/components/ui/*` — design-system primitives on Radix

## Error contract

Every error crossing the API is `{ "error": { "code", "message", "detail?",
"field?" } }` with codes from `internal/apperr`. The frontend localises by
`code`; `detail` carries sanitised upstream provider messages (API keys are
redacted).
