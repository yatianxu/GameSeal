# CLI 契约（公开 API，只增不改）

## `--json` 标准信封

```json
{
  "ok": true,
  "command": "init",
  "exit_code": 0,
  "duration_ms": 3,
  "data": {},
  "warnings": [],
  "error": null
}
```

- `--json` 模式下 stdout **只**输出一个信封；人类可读信息走 stderr。
- `exit_code` 与进程退出码严格一致（E2E 断言）。
- 信封中永远不会出现私钥原文，只出现 `key_fingerprint`（`gsk:` + 12 hex）。

## 退出码

| 码 | 含义 | 常量 |
| --- | --- | --- |
| 0 | 成功 | `exitcode.OK` |
| 1 | 运行时错误 / 功能未实现 | `exitcode.Runtime` |
| 2 | 参数 / 配置错误 | `exitcode.Usage` |
| 3 | 私钥异常（缺失、格式错、权限非 0600） | `exitcode.Key` |
| 4 | Staging 锁冲突 | `exitcode.StagingLocked` |
| 10 | 审计发现高危泄漏，阻断发版 | `exitcode.AuditBlocked` |
| 20 | 取证未命中 | `exitcode.ForensicsNoHit` |

## 子命令

| 命令 | 状态 |
| --- | --- |
| `gameseal version` | ✅ |
| `gameseal init --project-id <id> [--engine unity\|godot\|generic]` | ✅ |
| `gameseal protect <file-or-dir> -o <out-dir-or-zip> [--heatmap] [--build-id ...]` | ✅（非破坏性导出受保护资产 + 可选 20× 热力图 + `evidence.seal`，绝不改动源文件） |
| `gameseal wrap [--build-id ...] [--commit ...] [--skip-audit] -- <cmd...>` | ✅（自动 `audit → stage apply → SanitizedEnv 运行构建命令 → 无论成败强制 stage restore`） |
| `gameseal doctor` | ✅（检测 6 大内置库、4 大外部轮子就绪度与引擎加密打包清单） |
| `gameseal stage apply / restore / status` | ✅（`restore` 输出逐文件 SHA-256 `verified_files` 核验证明） |
| `gameseal audit <target>` | ✅ |
| `gameseal verify <suspect> [--seal ...] [--report-html ...]` | ✅ |
| `gameseal seal check <file>` / `inspect <file>` | ✅ |
| `gameseal ui [--port <n>] [--no-open] [--log-file <path>]` | ✅（127.0.0.1 离线中/英双语 5 工作区向导前端 + 资产导出 + 启动/报错日志） |
| `gameseal mcp` | ✅（只读 stdio：`gameseal_status` / `audit` / `verify` / `seal_check`） |

全局参数：`--json`、`-C/--dir <project>`。
