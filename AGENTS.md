# AGENTS.md — AI 编码代理工作规范

本文件为在 GameSeal 仓库中工作的 AI 编码代理（Antigravity / Codex / Claude Code / Cursor 等）提供强制性工程约束与工作流指南。修改任何代码前，请先阅读本文件与 [docs/README.md](docs/README.md)。

---

## 1. 项目定位与权威文档

GameSeal 是面向独立游戏的**开源、离线、零污染**防解包编排与盲水印取证工具链（Apache-2.0，Go 单二进制，Unity 首发、Godot 紧随）。

- 产品与技术总设计：[docs/design/GameSeal_Design_v0.1.pdf](docs/design/GameSeal_Design_v0.1.pdf)
- 架构与依赖方向：[docs/architecture.md](docs/architecture.md)
- CLI 公开契约：[docs/cli-contract.md](docs/cli-contract.md)
- 密码学、水印与金丝雀规范：[docs/cryptography-and-forensics.md](docs/cryptography-and-forensics.md)
- `evidence.seal` 存证规范：[docs/evidence-format.md](docs/evidence-format.md)
- Staging 事务与本地 Web UI API：[docs/staging-and-webui-api.md](docs/staging-and-webui-api.md)
- 依赖库与许可证隔离：[docs/dependencies-and-licensing.md](docs/dependencies-and-licensing.md)
- 测试策略与防污染闸：[docs/testing.md](docs/testing.md)
- 协作协议与 DCO：[CONTRIBUTING.md](CONTRIBUTING.md)

---

## 2. 不可违背的红线（违反即拒绝合并）

1. **单核三壳（Single Core, Three Shells）**
   - 所有算法、密码学、水印、金丝雀、审计、存证、Staging 事务逻辑必须放在 `internal/core/**`。
   - `cmd/gameseal`、`internal/cli`、`internal/server`、`internal/mcp`、`webui/`、`plugins/`、`ai/` 均为极薄外壳，**严禁在外壳中实现核心算法**。
   - **依赖方向强制**：`internal/core/**` 严禁 import `internal/cli`、`internal/server`、`internal/mcp` 或 `internal/adapters`。
2. **许可证隔离（No Copyleft Linked）**
   - 直接编译进 Go 二进制的依赖只允许 **MIT / BSD / Apache-2.0 / ISC**。
   - 严禁静态链接 GPL / LGPL / AGPL / MPL / SSPL 代码。外部工具（Obfuz、GDMaim、blind_watermark、Mist/Glaze 等）一律通过 `internal/adapters` 以**独立子进程**调用。
   - 新增或升级任何 Go 依赖后，必须运行 `make licenses` 并同步更新 [NOTICE](NOTICE)。
3. **源工程零污染（Zero Source Pollution）**
   - 任何修改用户游戏工程文件的逻辑必须走 `internal/core/staging` 的 WAL 事务（`PREPARING → APPLYING → APPLIED → RESTORING`）与同目录临时文件 + 原子 `os.Rename`。
   - 严禁触碰 Unity `.meta` 与 Godot `.import`（由 `internal/core/assets.Matcher` 硬编码保护）。
4. **柯克霍夫原则（Kerckhoffs's Principle）**
   - 源码完全公开，**禁止硬编码嵌入特征**（无固定文件头、无固定像素坐标、无固定 JSON 键名）。
   - 所有嵌入选点与置乱必须由私钥经 `internal/core/crypto`（HKDF-SHA256 + ChaCha20）确定性派生；`K_wm` 仅绑定 `project_id`，绝不混入原文件名。
5. **私钥隔离（Secret Boundary）**
   - 私钥（`.gameseal.key`、`gsk_v1_<64hex>`、`GAMESEAL_SECRET`）严禁出现在日志、`--json` 输出、Web UI API、MCP 工具返回、测试夹具、错误消息或 Git 历史中。
   - `internal/server` 强制绑定 `127.0.0.1` 随机端口 + `X-GameSeal-Token` + `Host`/`Origin` 校验。
   - `internal/mcp` 强制只读审计型，所有工具必须标注 `ReadOnlyHint=true` 且不暴露私钥、不执行写入。
   - 启动任何外部子进程必须使用 `adapters.SanitizedEnv(os.Environ())` 剥离 `GAMESEAL_SECRET` / `GAMESEAL_KEY*`。
6. **公开契约只增不改**
   - `internal/exitcode` 中的退出码值（`0/1/2/3/4/10/20`）、`--json` 标准信封字段、载荷位布局、`evidence.seal` 结构属于公开契约；任何破坏性修改必须先在 `docs/adr/` 提交 ADR。

---

## 3. 仓库结构速查

| 路径 | 职责 |
| --- | --- |
| `cmd/gameseal/` | 单二进制入口（仅分发至 `internal/cli`） |
| `internal/cli/` | Cobra 命令树、`--json` 信封、退出码映射 |
| `internal/config/` | `gameseal.yaml` 严格解析、`init`、私钥加载（POSIX 强制 `0600`） |
| `internal/exitcode/` | 分层退出码契约 |
| `internal/core/crypto/` | `MasterKey`（脱敏 `String()`）、HKDF-SHA256 域隔离、ChaCha20 确定性流 |
| `internal/core/assets/` | `doublestar` 跨平台 Glob 匹配 + 不可绕过的元数据/秘密排除 |
| `internal/core/watermark/` | 64-bit 载荷 + CRC-8、纯 Go 8×8 DCT + RS(16,8)、4 层贴图防破坏闸、`Provider` 接口 |
| `internal/core/canary/` | JSON 浮点微尾数（通道 A）、零宽字符（通道 B）、Level 1/2 双模式提取 |
| `internal/core/audit/` | 发版产物与引擎配置泄漏扫描规则引擎 |
| `internal/core/evidence/` | `evidence.seal` 三层防篡改（AES-256-GCM AAD + `seal_sha256` + RFC 3161） |
| `internal/core/forensics/` | 盲水印 + 金丝雀 Level 1/2 统一取证验证与离线 HTML 报告导出 |
| `internal/core/staging/` | WAL 事务暂存、原子替换、崩溃回滚 |
| `internal/adapters/` | Unity / Godot 适配器与外部子进程 `SanitizedEnv` |
| `internal/server/` | `127.0.0.1` 本地 Web UI 后端、安全中间件与脱敏启动/错误日志 |
| `internal/mcp/` | 只读审计型 stdio MCP Server（`mark3labs/mcp-go`） |
| `webui/` | `//go:embed` 零 CDN 双语（`zh-CN`/`en-US`）离线前端 |
| `plugins/` | Unity UPM（v0.2）与 Godot `EditorExportPlugin`（v0.3）极薄钩子 |
| `ai/` | `SKILL.md` 与引擎专项安全排查清单 |
| `test/e2e/` | 黑盒端到端测试（build tag `e2e`）与只读夹具 `testdata/` |
| `scripts/` | 秘密/大文件守卫、工作区洁净检查、SPDX 检查、许可证隔离检查 |

---

## 4. 常用命令（提交前必须跑通）

```bash
make hooks        # 首次克隆后安装 .githooks（防私钥入库、强制 DCO 与 Conventional Commits）
make webui        # 重新编译 webui/dist 离线前端
make fmt          # 格式化 Go 代码
make test         # 单元测试（含 -race）
make e2e          # 黑盒 E2E（build tag: e2e）
make lint         # golangci-lint run ./...
make licenses     # 检查编译进二进制的全部模块是否为宽松许可证
make check        # fmt-check + vet + headers + secrets + test + e2e + verify-clean
make verify-clean # 校验工作区无脏文件、无隐藏的 .gameseal.key / .gameseal-staging / *.seal 泄漏
```

---

## 5. 代码与测试卫生规范

1. **SPDX 文件头**：所有新建 `.go`、`.sh`、`.cs`、`.gd` 文件顶部必须包含：
   ```go
   // Copyright 2026 The GameSeal Authors
   // SPDX-License-Identifier: Apache-2.0
   ```
2. **纯 Go / 零 CGo**：发布构建强制 `CGO_ENABLED=0`（跨平台单文件），禁止引入必须依赖 CGo 的库。
3. **测试防污染（极重要）**：
   - 单元测试只允许写入 `t.TempDir()`，禁止写入包目录、仓库根或 `$HOME`。
   - 需要测试私钥时在测试运行时调用 `crypto.GenerateKey(...)` 动态生成；**绝不要**在代码或夹具里写 `gsk_v1_` + 64 hex 字符串。
   - E2E 测试必须通过 `sandbox(t, fixture)` 复制 `test/e2e/testdata/` 到临时目录后再运行；`TestMain` 会在前后校验 `testdata/` 树哈希，CI 也会先 `chmod -R a-w test/e2e/testdata`。
   - E2E 必须使用 `run()` 隔离 `HOME`/`USERPROFILE`/`XDG_*`/`GAMESEAL_SECRET`。
   - 夹具图片优先程序化生成；如需提交静态夹具文件，单个文件必须 `< 512 KB`（全局硬上限 `1 MiB`）并在 `test/e2e/testdata/README.md` 标明来源与许可。
4. **错误处理与 lint**：
   - 已知业务错误使用 `exitcode.New(exitcode.Xxx, err)` 包装；不要在 `internal/core/**` 中直接 `os.Exit` 或 `fmt.Println`。
   - 使用 `errors.Is` / `errors.As`（`errorlint`）；不要忽略 `Close()` 写回错误（`errcheck`）；注意 `gosec` 规则（仅在确需共享的非敏感文件权限处写带理由的 `//nolint:gosec`）。

---

## 6. 提交、迭代与协作规范

1. **DCO 强制签名**：所有 commit 必须使用 `git commit -s` 生成 `Signed-off-by:` 行。
2. **Conventional Commits**：格式为 `type(scope): subject`（如 `feat(watermark): implement 8x8 DCT embedding`、`docs(adr): add ADR-0002`）。
3. **路线图对齐**：按 [docs/roadmap.md](docs/roadmap.md) 推进，不要跨越当前阶段引入重型未约定依赖；每项用户可见变化同步更新 [CHANGELOG.md](CHANGELOG.md) 的 `[Unreleased]` 段。
4. **文档同步**：修改 CLI 参数/退出码、配置字段、API 路由或文件格式时，必须在同一 PR 更新 `docs/` 对应文档。
