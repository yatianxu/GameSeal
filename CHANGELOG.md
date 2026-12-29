# Changelog

All notable changes to this project are documented here.
Format: [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/); versioning: [SemVer](https://semver.org/lang/zh-CN/).

## [Unreleased]

### Added
- Go monorepo skeleton following design spec v0.1 (单核三壳 layout).
- `gameseal` CLI command tree with standard `--json` envelope and layered exit codes.
- `gameseal init`: creates `gameseal.yaml`, a `0600` `.gameseal.key`, and idempotently updates `.gitignore`.
- `gameseal stage status`: read-only WAL staging inspection.
- `internal/core/crypto`: key format `gsk_v1_…`, HKDF-SHA256 domain-separated sub-keys, ChaCha20 deterministic stream, redacted formatting.
- `internal/core/assets`: `doublestar/v4` cross-platform glob matcher with hardcoded `.meta`/`.import`/secret protections.
- `internal/core/watermark`: 64-bit payload (`ver` / `author_tag` / `build_tag` / `asset_tag` / `crc8`), 4-layer guard types, `Provider` interface, pure-Go PNG/JPEG/WebP decoding (`golang.org/x/image`).
- `internal/core/canary` & `internal/core/audit`: domain types and interfaces per design spec v0.1.
- `internal/core/evidence` & `gameseal seal check/inspect`: 3-layer tamper-evident `evidence.seal` (AES-256-GCM AAD + public `seal_sha256` + RFC 3161 slot).
- `internal/adapters`: `EngineAdapter` / `ExternalTool` contracts and `SanitizedEnv` secret isolation.
- `internal/server` & `webui/`: loopback-only `127.0.0.1` Web UI server with one-time token, Host/Origin guards, and `//go:embed` offline placeholder.
- `internal/mcp`: read-only audit stdio MCP server skeleton (`mark3labs/mcp-go`).
- `AGENTS.md` and expanded `docs/` specification suite (`docs/README.md`, cryptography, evidence, staging/Web UI API, dependencies/licensing, roadmap, ADR index & template).
- Repository governance: Apache-2.0, NOTICE, DCO, Code of Conduct, Security policy, Governance.
- CI (lint / unit / license isolation / secret scan / cross-build), E2E workflow, DCO check, clean-tree guard, pre-commit hooks.
