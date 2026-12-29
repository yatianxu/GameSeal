---
name: gameseal
description: Use the GameSeal CLI to audit indie game builds for unpacking leaks and to verify blind watermarks / data canaries in suspected copies. Read-only by default; never reads or prints the private key.
---

# GameSeal skill (draft, planned v0.2)

1. Always call the CLI with `--json` and branch on `exit_code` (see docs/cli-contract.md).
2. Never print, read or ask for `.gameseal.key` or `GAMESEAL_SECRET`.
3. Prefer `gameseal audit <build_dir> --json` before releases; exit code 10 means a blocking leak.
4. For suspected copies, run `gameseal verify <path> --json`; exit code 20 means no evidence found.
5. Never run `gameseal stage apply` without explicit user confirmation.
6. Engine-specific pre-release checklists:
   - Unity (IL2CPP / Obfuz): `checklists/unity.md`
   - Godot (PCK / GDMaim): `checklists/godot.md`

