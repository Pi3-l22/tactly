# Changelog

All notable changes are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/) and the project uses
[Semantic Versioning](https://semver.org/).

## [1.0.0] — 2026-12

First open-source release: a complete rewrite of the former closed-source
CupidCue app.

### Added
- Bring-your-own-model: native OpenAI-compatible, Anthropic and Gemini clients
  with streaming, image input and model discovery; 16 provider presets
  including local Ollama / LM Studio.
- Four modes: reply, polish, opener and “read them” analysis.
- 1–3 streamed candidates per generation, regenerate, inline editing.
- Contacts with relationship, initiative and profile; per-contact timelines
  used as context; manual logging and screenshot import via vision models.
- 20 built-in styles defined as Markdown templates, custom styles and
  shareable style packs.
- Opt-in voice learning with LLM distillation and deterministic fallback.
- Output guard with privacy, prompt-injection, speaker-reversal and format
  checks plus a single constrained repair.
- Desktop apps (Windows, macOS, Linux) on Wails v3 and a self-hosted web
  server with password login, CSRF protection, SSE streaming, PWA and Docker.
- Encrypted backups (scrypt + AES-256-GCM), merge/replace import.
- Chinese and English UI, dark mode, responsive layout, global search.

### Removed
- The built-in free service, paid premium service, licence server and all
  related telemetry — Tactly now only talks to the provider you configure.
- The real-person “童锦程” featured style.
