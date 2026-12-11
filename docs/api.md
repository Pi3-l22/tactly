# HTTP API

The frontend talks to this API in both editions. It is not a stable public API
yet, but it is simple to script against a self-hosted instance.

- All bodies are JSON. State-changing requests must send `X-Tactly: 1`
  (CSRF protection).
- Self-hosted servers require a session cookie from `POST /api/auth/login`.
- Errors: `{"error": {"code": "...", "message": "...", "detail": "...", "field": "..."}}`
  with codes listed in `internal/apperr/apperr.go`.

## Session

| Method | Path | Body / notes |
|---|---|---|
| GET | `/healthz` | `ok` |
| GET | `/api/meta` | `{info, authRequired, authenticated}` |
| POST | `/api/auth/login` | `{password}` → sets `tactly_session` cookie |
| POST | `/api/auth/logout` | |
| GET | `/api/bootstrap` | settings, profile, providers, presets, styles, contacts, learning, quick-chat summary |

## Settings & profile

| Method | Path | |
|---|---|---|
| GET/PUT | `/api/settings` | `Settings` |
| GET/PUT | `/api/profile` | `Profile` |

## Providers

| Method | Path | |
|---|---|---|
| GET | `/api/providers` | keys are never returned (`hasKey`, `keyHint`) |
| POST | `/api/providers` | `{preset, name, kind, baseURL, model, apiKey?, temperature?, maxTokens?, headers?}` |
| PUT | `/api/providers/{id}` | omit `apiKey` to keep the stored key |
| DELETE | `/api/providers/{id}` | |
| POST | `/api/providers/models` | `{providerID?, draft?, apiKey?}` → `[{id, displayName}]` |
| POST | `/api/providers/test` | `{providerID?, draft?, apiKey?, model?}` → `{ok, latencyMs, reply}` |

## Contacts, styles, messages

| Method | Path | |
|---|---|---|
| GET/POST | `/api/contacts` | |
| GET/PUT/DELETE | `/api/contacts/{id}` | delete cascades messages and learning data |
| GET/POST | `/api/styles` | built-in + custom |
| PUT/DELETE | `/api/styles/{id}` | custom only |
| POST | `/api/styles/export` | `{ids: []}` → style pack |
| POST | `/api/styles/import` | style pack |
| GET | `/api/conversations/{contact}/messages?before=&limit=` | `{contact}` = id or `_quick` |
| POST | `/api/conversations/{contact}/messages` | `{messages: [{role: "them"\|"me", content}], source: "manual"\|"imported"}` |
| DELETE | `/api/conversations/{contact}/messages` | clear history |
| PATCH | `/api/messages/{id}` | `{content?}` / `{selected?}` / `{role?}` |
| DELETE | `/api/messages/{id}` | |
| POST | `/api/messages/{id}/adopt` | adopt an edited reply as a learning sample |
| GET | `/api/search?q=` | |

## Generation

`POST /api/generate`

```json
{
  "streamID": "client-generated id (optional)",
  "contactID": "",
  "mode": "reply | polish | opener | analyze",
  "text": "their message / your draft / your intent",
  "context": "optional background",
  "styleID": "high-empathy",
  "length": "short | medium | long | custom",
  "customMin": 20, "customMax": 60,
  "candidates": 1,
  "providerID": "optional override", "model": "optional override",
  "sourceMessageID": "retry from an existing input message",
  "regenerateMessageID": "add candidates to an existing reply"
}
```

- With `Accept: text/event-stream` the response is a stream of events:
  `input` (the saved input message), `delta` (`index`, `delta`),
  `candidate` (final cleaned text per index), then `done` (`result`) or
  `error` (`error`).
- Without it, the response is `{streamID, input, output}`.
- `POST /api/generate/cancel` `{streamID}` stops a running generation.
- An empty `text` in reply/analyze mode uses the latest message from the
  other person.

```bash
curl -N -b cookies.txt -H 'X-Tactly: 1' -H 'Accept: text/event-stream' \
  -d '{"mode":"reply","text":"今天好累啊"}' http://localhost:8080/api/generate
```

`POST /api/vision/extract` `{images: [{mime, data: base64}]}` →
`{contactName, messages: [{role, text}], model}`.

## Learning, backup, data

| Method | Path | |
|---|---|---|
| GET/DELETE | `/api/learning` | status / clear all |
| POST | `/api/learning/rebuild` | re-distil profiles |
| GET | `/api/learning/samples?limit=&offset=` | |
| DELETE | `/api/learning/samples/{id}` | |
| POST | `/api/backup/export` | `{password, includeKeys}` → file download |
| POST | `/api/backup/preview` | `{data: base64, password}` |
| POST | `/api/backup/import` | `{data, password, mode: "merge"\|"replace"}` |
| GET | `/api/data/stats` | |
| POST | `/api/data/reset` | `{confirm: "RESET"}` |
