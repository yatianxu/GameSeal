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
| `gameseal stage status` | ✅ |
| `gameseal seal check <file>` / `inspect <file>` | ✅ |
| `gameseal ui` | ✅ 骨架（127.0.0.1 + Token + `/api/v1/status`） |
| `gameseal mcp` | ✅ 骨架（只读 stdio + `gameseal_status`） |
| `gameseal stage apply` / `restore` | 🚧 v0.1 |
| `gameseal audit <target>` | 🚧 v0.1 |
| `gameseal verify <suspect>` | 🚧 v0.1 |

全局参数：`--json`、`-C/--dir <project>`。
