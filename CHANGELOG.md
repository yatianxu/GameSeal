# Changelog

All notable changes to this project are documented here.
Format: [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/); versioning: [SemVer](https://semver.org/lang/zh-CN/).

## [Unreleased]

### Added
- Go monorepo skeleton following design spec v0.1 (单核三壳 layout).
- `gameseal` CLI command tree with standard `--json` envelope and layered exit codes.
- `gameseal init`: creates `gameseal.yaml`, a `0600` `.gameseal.key`, and idempotently updates `.gitignore`.
- `gameseal stage status`: read-only WAL staging inspection.
- `internal/core/crypto`: key format `gsk_v1_…`, HKDF-SHA256 domain-separated sub-keys, redacted formatting.
- Repository governance: Apache-2.0, NOTICE, DCO, Code of Conduct, Security policy, Governance.
- CI (lint / unit / license isolation / secret scan / cross-build), E2E workflow, DCO check, clean-tree guard, pre-commit hooks.
