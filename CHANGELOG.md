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
- `internal/core/watermark`: pure-Go GF(256) RS(16,8) codec (4-byte ECC), 8×8 DCT differential mid-frequency watermark with ChaCha20 balanced tile permutation, 4-layer texture guard, 64-phase + tile-offset anti-crop search, PSNR auto-step-down, and 20× diff heatmap.
- `internal/core/canary`: Channel A float micro-tail (`<1e-4` rel err), Channel B zero-width characters, Level 1 structured recovery, and Level 2 keyless binomial p-value (`p < 1e-9`) surviving AI key renaming.
- `internal/core/staging`: full WAL transaction (`apply` / `restore` with `O_EXCL` lock, hash-named backups, atomic rename backoff retry, manual-edit conflict preservation, and `evidence.seal` generation).
- `internal/core/audit` & `internal/core/forensics`: release leak scanner (`.pdb`, secrets, Unity Mono, unencrypted Godot `.pck`), unified verifier, and offline HTML evidence report exporter.
- `internal/core/evidence`: 3-layer tamper-evident `evidence.seal` + pure-Go RFC 3161 TSA request builder & offline verifier.
- `internal/server` & `webui/`: full REST API (`/api/v1/init`, `/api/v1/logs`, `/api/v1/logs/client`), structured startup/error logging with secret/token redaction, desktop browser auto-launch with headless SSH tunnel hints (`--port`/`--no-open`/`--log-file`), `zh-CN`/`en-US` i18n module, tactile `disabledReason` feedback on every unavailable button, and 6-workspace offline UI (`//go:embed`).
- `README.md` & `docs/`: complete installation, CLI, Web UI (including SSH tunneling), Unity/Godot plugin, and MCP usage documentation.
- `internal/mcp`: complete read-only stdio MCP server (`gameseal_status`, `gameseal_audit`, `gameseal_verify`, `gameseal_seal_check`).
- `internal/adapters` & `plugins/`: Unity UPM build hook + IL2CPP/Obfuz audit (v0.2), Godot `EditorExportPlugin` + PCK/GDMaim audit + `ExternalWatermarkProvider` subprocess wrapper (v0.3).
- `AGENTS.md` and expanded `docs/` specification suite (`docs/README.md`, cryptography, evidence, staging/Web UI API, dependencies/licensing, roadmap, ADR index & template).
- `internal/core/protect`: non-destructive project asset scanner (`ScanProject`), JSON canary float before/after diff & simulated Level 2 `p_value` preview (`PreviewJSONDiff`), and batch protected directory/ZIP export (`ProtectPath`, `ProtectFilesToZip`) bundling `evidence_*.seal` and optional 20× heatmaps without modifying originals.
- `internal/core/staging`: per-file byte-exact SHA-256 restore proof (`RestoredFileProof` / `verified_files`) returned on `stage restore`.
- `internal/adapters` & `scripts/providers/blind_watermark_bridge.py`: PRD §7 toolchain inspector (`InspectToolchain` for 6 built-in Go libraries + Obfuz, GDMaim + Godot PCK AES-256, `blind_watermark`, Mist/Glaze), 256-bit Godot PCK key generator, `StyleShieldProvider` subprocess wrapper, and Python `blind_watermark` bridge.
- CLI: added `gameseal protect`, `gameseal wrap` (guaranteed `defer` restore on build success or failure under `SanitizedEnv`), and `gameseal doctor`.
- Web UI: redesigned into 5 plain-language indie-game workspaces (**Quick Protect & Export**, **4-Step Encrypted Release Pipeline**, **Hardening & Toolchain**, **Forensics & Vault**, **Settings & Logs**) with direct watermark PNG / 20× heatmap / canary JSON / batch ZIP / `.seal` downloads and full `zh-CN`/`en-US` copy.
- Repository governance: Apache-2.0, NOTICE, DCO, Code of Conduct, Security policy, Governance.
- CI (lint / unit / license isolation / secret scan / cross-build), E2E workflow, DCO check, clean-tree guard, pre-commit hooks.
