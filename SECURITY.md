# Security policy

## Reporting a vulnerability

Please **do not open a public issue** for security problems. Use
[GitHub private vulnerability reporting](https://github.com/Pi3-l22/tactly/security/advisories/new)
instead. Include the version, edition (desktop or self-hosted), steps to
reproduce and the impact. You should receive an answer within a week.

## Supported versions

Only the latest release receives security fixes.

## Scope and threat model

See [docs/privacy.md](docs/privacy.md). In short:

- API keys are encrypted at rest (AES-256-GCM) with a master key kept in the OS
  keychain (desktop) or a key file / `TACTLY_SECRET_KEY` (server). They are
  never returned to the UI.
- Chat history and profiles are stored unencrypted in a local SQLite database
  protected by file permissions; use full-disk encryption on shared machines.
- The self-hosted server is single-user. Always put it behind HTTPS when it is
  reachable beyond your LAN.
- Prompt-injection defences reduce, but cannot eliminate, the risk that a
  model reveals context it was given. Do not store secrets in profiles.
