<div align="center">

<img src="frontend/public/favicon.svg" width="96" alt="Tactly logo" />

# Tactly

**An open-source, privacy-first assistant for tactful conversations — powered by your own AI model.**

[![CI](https://github.com/Pi3-l22/tactly/actions/workflows/ci.yml/badge.svg)](https://github.com/Pi3-l22/tactly/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Pi3-l22/tactly?include_prereleases&sort=semver)](https://github.com/Pi3-l22/tactly/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-f0436b.svg)](LICENSE)
![Platforms](https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux%20%7C%20Web-555)

[简体中文](README.md) · English

<img src="docs/images/chat-light.png" alt="Tactly chat" width="860" />

</div>

---

Not sure how to answer their message? Struggling to say what you mean? Can't read between the lines?
Tactly uses your relationship, your chat history and your own way of talking to draft replies that **sound like you**.

- 🔐 **Your data stays yours** — no account, no cloud, no telemetry. Chats live in a local database, API keys are encrypted with the OS keychain, and requests go straight to the provider you configure.
- 🔌 **Bring your own model** — OpenAI, Claude, Gemini, DeepSeek, Qwen, Kimi, GLM, Doubao, SiliconFlow, OpenRouter, Groq, xAI, Mistral, local models through Ollama / LM Studio, or any OpenAI-compatible endpoint.
- 🖥️ **Desktop + self-hosted web** — native apps for Windows, macOS and Linux, or one Docker command to run it on a NAS/server and use it from your phone (installable PWA).

## ✨ Features

| | |
|---|---|
| 💬 **Four modes** | **Reply** to their message · **Polish** your draft · **Opener** to start a conversation · **Read them** — mood, intent, subtext and suggested directions |
| ⚡ **Streaming + options** | Watch replies stream in; generate 1–3 options at once and page through them |
| 🎭 **20 styles** | Tactful, playful, warm, direct, steady, heartfelt… plus character styles; create your **own styles** and share them as **style packs** |
| 👥 **Contact profiles** | Relationship stage, initiative, personality, shared history — replies keep the right distance and never recite the profile |
| 🧠 **Context** | One timeline per contact used as context; log real messages or **import chat screenshots** with a vision model |
| 🎓 **Voice learning** | Edit a reply and click “Adopt & learn”; Tactly distils your wording, rhythm and length preferences (opt-in, local only) |
| 🛡️ **Guardrails** | Catches profile leaks, prompt injection, “as an AI” talk, reversed speakers and stage directions, then repairs once automatically |
| 🌏 **Bilingual** | Chinese / English UI; reply language can follow the other person |
| 🌗 **Modern UI** | Dark/light themes, responsive layout, global search (Ctrl/⌘ K) |
| 💾 **Backups** | Encrypted export (scrypt + AES-256-GCM), optionally including API keys; merge or replace on import |

## 🚀 Getting started

**Desktop** — download from [Releases](https://github.com/Pi3-l22/tactly/releases) (Windows installer/portable, macOS universal, Linux AppImage/deb/tar.gz) and follow the first-run wizard.

**Self-hosted web**

```bash
docker run -d --name tactly -p 8080:8080 -v tactly-data:/data ghcr.io/pi3-l22/tactly:latest
docker logs tactly   # prints a random login password on first start
```

See the [self-hosting guide](docs/self-hosting.md) for compose, HTTPS reverse proxies, systemd and environment variables.

**No API key?** Install [Ollama](https://ollama.com), run `ollama pull qwen3` and choose Ollama in Tactly — fully offline. See [provider setup](docs/providers.md).

## 🛠️ Development

Requires Go 1.26+ and Node.js 22+.

```bash
cd frontend && npm ci && npm run build && cd ..
go run ./cmd/mockllm &                                  # fake model, no key needed
go run ./cmd/tactly-server -addr 127.0.0.1:8080 -no-auth -data ./data
cd frontend && npm run dev                               # hot reload, proxies /api
wails3 dev                                               # desktop (wails3 v3.1.0)
```

More in [development](docs/development.md), [architecture](docs/architecture.md), [HTTP API](docs/api.md) and [CONTRIBUTING](CONTRIBUTING.md).

## ⚖️ License

[MIT](LICENSE) © 2026 Pi3-l22 and Tactly contributors. Featured style rules are adapted from several open-source projects — see [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES.md). Character styles are entertainment personas and do not represent any real person.

> Tactly is a communication aid, not a manipulation tool. Its prompts and guardrails are built around sincerity and respect for boundaries — please use it that way.
