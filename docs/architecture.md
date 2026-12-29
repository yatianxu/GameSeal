# 架构概览

> 权威来源：[GameSeal 技术与产品设计总方案 v0.1](design/GameSeal_Design_v0.1.pdf)。本文只记录与代码组织相关的要点。

## 依赖方向（强制）

```mermaid
flowchart TD
    main["cmd/gameseal"] --> cli["internal/cli"]
    cli --> core
    server["internal/server (Web UI)"] --> core
    mcp["internal/mcp (read-only)"] --> core
    adapters["internal/adapters"] --> core
    cli --> server
    cli --> mcp
    subgraph core["internal/core"]
        crypto
        assets
        watermark --> crypto
        canary --> crypto
        canary --> watermark
        evidence --> crypto
        evidence --> canary
        staging --> watermark
        staging --> canary
        staging --> evidence
        staging --> assets
        audit --> assets
    end
    config["internal/config"] --> assets
    config --> crypto
    core --> config
    core --> exitcode["internal/exitcode"]
```

- `internal/core/**` **不得** import `cli` / `server` / `mcp` / `adapters`。
- 外壳只做参数解析、序列化与展示。
- 外部重型工具（Obfuz、GDMaim、blind_watermark、Mist/Glaze）只能通过 `adapters` 以**子进程**调用，并通过 `adapters.SanitizedEnv` 剥离 `GAMESEAL_SECRET`。
- 延伸文档：[密码学与盲水印](cryptography-and-forensics.md) · [存证包格式](evidence-format.md) · [Staging 与 Web UI API](staging-and-webui-api.md) · [依赖与许可证隔离](dependencies-and-licensing.md)。

## 密钥派生

`.gameseal.key`（`gsk_v1_` + 64 hex，0600）或 `GAMESEAL_SECRET` → HKDF-SHA256(salt=`project_id`, info=`gameseal/v1/<purpose>`)：

| 子密钥 | 用途 |
| --- | --- |
| `K_wm` | 水印选点与置乱 |
| `K_canary` | 金丝雀选点 |
| `K_tag` | 作者防伪签名 |
| `K_seal` | AES-256-GCM 存证包 |

`MasterKey` 实现了脱敏的 `String()`/`GoString()`，任何 `fmt` 输出都只会显示指纹。

## Staging 状态机

```mermaid
stateDiagram-v2
    [*] --> CLEAN
    CLEAN --> PREPARING: stage apply (O_EXCL lock.json)
    PREPARING --> APPLYING: backups written
    APPLYING --> APPLIED: atomic rename done
    APPLIED --> RESTORING: stage restore
    RESTORING --> CLEAN: originals restored, lock removed
```
