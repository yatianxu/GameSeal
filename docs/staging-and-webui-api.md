# 零污染 Staging 事务与本地 Web UI API

> 对应设计文档第六章。实现位置：[internal/core/staging](../internal/core/staging) 与 [internal/server](../internal/server)。

---

## 1. WAL 事务回滚机制（`Stage → Build → Restore`）

平时开发不触碰任何美术原图与配置表；仅在导出成品包的构建窗口期内原子替换，打包结束或引擎异常崩溃后 100% 幂等还原。

### 1.1 目录结构（`.gameseal-staging/`，已强制 `.gitignore`）

```
.gameseal-staging/
├── lock.json       # O_EXCL 原子创建，防止重入覆盖干净备份
├── manifest.json   # 记录每个已处理文件的 original_sha256 / protected_sha256 / backup_key
└── backups/        # 按原文件 SHA-256 命名的原始只读副本
```

### 1.2 单向状态机

`CLEAN` → `PREPARING` → `APPLYING` → `APPLIED` → `RESTORING` → `CLEAN`

- **加锁防重入**：`stage apply` 通过 `os.O_CREATE|os.O_EXCL` 创建 `lock.json`；若锁已存在立即返回退出码 `4`（`exitcode.StagingLocked`），绝不覆盖已有干净备份。
- **原子替换与 Windows 退避**：写入保护后文件时采用「同目录临时文件 + `fsync` + 原子 `os.Rename`」，在 Windows 上遇到编辑器/杀毒软件句柄占用时执行指数退避重试。
- **引擎元数据零触碰**：由 `internal/core/assets.Matcher` 硬编码保护，严禁修改 Unity `*.meta` 与 Godot `*.import`。
- **冲突安全还原**：`stage restore` 还原前校验工作区当前文件哈希是否等于 `manifest.json` 中的 `protected_sha256`：
  - 相等 → 安全还原原文件；
  - 不等（开发者在构建期手动修改了文件）→ **默认保留现场并输出冲突告警而不覆盖**，防止丢失人工改动。
- **崩溃自愈**：若引擎或构建脚本在 `PREPARING`/`APPLYING`/`APPLIED` 任意阶段异常退出，再次执行 `gameseal stage restore` 或在 Web UI 点击「一键回滚」即可幂等还原。

---

## 2. 本地 Web UI 安全模型

GameSeal 通过 `//go:embed` 将零 CDN 离线前端（[webui/](../webui)）内置到单二进制中，由 `gameseal ui` 启动。

| 防护项 | 强制实现（`internal/server`） |
| --- | --- |
| 仅回环监听 | 强制 `net.Listen("tcp", "127.0.0.1:0")`（随机空闲端口），绝不监听 `0.0.0.0` |
| 一次性令牌 | 启动生成 128-bit 真随机 `session_token`，通过 URL Hash（`http://127.0.0.1:<port>/#token=...`）传递，前端读取后立即 `history.replaceState` 清除地址栏 |
| API 鉴权 | 所有 `/api/v1/*` 必须携带 `X-GameSeal-Token` 并用恒定时间比较（`subtle.ConstantTimeCompare`） |
| 防 DNS Rebinding | `hostGuard` 仅放行 `127.0.0.1:<port>` 与 `localhost:<port>`，其余 `Host` 一律返回 `403` |
| 防 CSRF | 若请求包含 `Origin` 头，必须严格匹配 `http://127.0.0.1:<port>` 或 `http://localhost:<port>`，否则 `403` |
| 禁缓存与禁泄漏 | 所有 API 响应带 `Cache-Control: no-store`；**严禁向前端返回私钥原文**，仅返回脱敏 `key_fingerprint` |

---

## 3. REST API 端点规范

| 方法与路径 | 状态 | 职责 |
| --- | --- | --- |
| `GET /api/v1/status` | ✅ 已实现 | 返回项目配置概览、私钥脱敏指纹、Staging 状态、存证计数与日志路径 |
| `POST /api/v1/init` | ✅ 已实现 | 在未初始化目录内直接创建 `gameseal.yaml`、0600 `.gameseal.key` 并更新 `.gitignore` |
| `GET / PUT /api/v1/config` | ✅ 已实现 | 读取、严格校验并写回 `gameseal.yaml` |
| `POST /api/v1/staging/apply` | ✅ 已实现 | 触发 WAL 暂存注入并生成 `evidence_*.seal` |
| `POST /api/v1/staging/restore` | ✅ 已实现 | 引擎崩溃后一键幂等回滚源工程（返回逐文件 SHA-256 `verified_files` 证明与人工修改冲突保护） |
| `POST /api/v1/audit/run` | ✅ 已实现 | 扫描构建目录与 Unity/Godot 配置，返回 `high` / `warnings` / `passed` 三组明细 |
| `GET /api/v1/assets/scan` | ✅ 已实现 | 扫描工程资产并分类：可加盲水印贴图、4 层闸自动跳过贴图、可加金丝雀 JSON 配置表 |
| `POST /api/v1/assets/preview-json` | ✅ 已实现 | 预览 JSON 浮点数微尾数前后精确 Diff、最大相对误差与模拟 AI 改键后 Level 2 `p_value` |
| `POST /api/v1/assets/protect-batch` | ✅ 已实现 | 非破坏性批量处理整工程或拖拽资产并打包下载 `.zip`（含受保护资产、`evidence.seal` 与可选 20× 热力图） |
| `POST /api/v1/lab/watermark-preview` | ✅ 已实现 | 支持按工程内 `rel_path`、上传图片或内置样本预览 PSNR、20× 热力图、抗攻击提取并提供水印成品下载 |
| `GET /api/v1/toolchain` | ✅ 已实现 | 返回 6 大内置核心库、4 大 PRD §7 外部编排轮子就绪状态与引擎加密打包清单 |
| `POST /api/v1/toolchain/godot-pck-key` | ✅ 已实现 | 在内存生成 256-bit（64 hex）Godot `.pck` AES-256 加密密钥与 `export_presets.cfg` 片段 |
| `POST /api/v1/build/run` | ✅ 已实现 | 仅执行 `gameseal.yaml` 中已显式配置的 `build.command`（经 `SanitizedEnv` 剥离私钥） |
| `GET /api/v1/seals` | ✅ 已实现 | 列出本地 `evidence_*.seal` 存证包及其公开校验与 RFC 3161 状态 |
| `POST /api/v1/seals/inspect` | ✅ 已实现 | 解密查看指定存证包的资产与金丝雀明细 |
| `GET /api/v1/seals/download?file=...` | ✅ 已实现 | 安全下载指定 `evidence_*.seal` 归档文件（禁止目录穿越） |
| `POST /api/v1/forensics/verify` | ✅ 已实现 | 批量验证疑似抄袭图片/JSON，计算 Level 2 p-value 并导出离线 HTML 维权报告 |
| `GET / DELETE /api/v1/logs` | ✅ 已实现 | 查看或清空内存启动/API/报错日志（同步持久化至系统 Cache 日志文件，自动脱敏私钥与令牌） |
| `POST /api/v1/logs/client` | ✅ 已实现 | 记录前端未捕获异常至本地日志文件 |

### 启动参数与多语言

- `gameseal ui [--port <n>] [--no-open] [--log-file <path>]`：桌面环境自动打开浏览器，SSH/无头终端自动提示 `ssh -L` 转发命令。
- 前端内置简体中文（`zh-CN`）与英语（`en-US`）多语言模块，所有不可用按钮提供明确原因悬浮与点击 Toast 反馈。
