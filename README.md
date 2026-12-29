# GameSeal

[![CI](https://github.com/yatianxu/GameSeal/actions/workflows/ci.yml/badge.svg)](https://github.com/yatianxu/GameSeal/actions/workflows/ci.yml)
[![E2E](https://github.com/yatianxu/GameSeal/actions/workflows/e2e.yml/badge.svg)](https://github.com/yatianxu/GameSeal/actions/workflows/e2e.yml)
[![License: Apache-2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![DCO](https://img.shields.io/badge/DCO-required-green.svg)](CONTRIBUTING.md#1-许可与贡献者协议dco)

> 面向独立游戏的**开源、离线、零污染**防解包编排与盲水印取证工具链（Apache-2.0 · Go 单二进制 · 零 CGo · 零 CDN）。

GameSeal 不靠"提示词"让抄袭者的 AI 停手，而是用两道硬防线对抗「解包 + AI 洗稿 / 换皮」：

1. **事前加固**：发版前自动体检明文密钥、调试符号、Unity Mono 与未加密 Godot `.pck`，并编排 Obfuz / GDMaim / 引擎原生加密，废掉一键通用解包器。
2. **事后取证**：构建期通过 WAL 事务零污染注入**密钥驱动**的 8×8 DCT + RS(16,8) 频域盲水印与 JSON 数据金丝雀，留存三层防篡改的 `evidence.seal`，被抄后可无原图盲提取、抗 JPEG 压缩 / 非对齐裁剪 / AI 批量改键名，一键导出离线维权证据报告。

---

## 安装

### 方式 1：`go install`（需 Go ≥ 1.24；工具链会自动切换至 `go.mod` 版本）

```bash
go install github.com/yatianxu/GameSeal/cmd/gameseal@latest
gameseal version
```

### 方式 2：从源码构建单文件二进制

```bash
git clone https://github.com/yatianxu/GameSeal && cd GameSeal
make build          # 输出 ./bin/gameseal（内嵌完整离线 Web UI，约 13 MB）
```

> 或从 [GitHub Releases](https://github.com/yatianxu/GameSeal/releases) 下载对应平台单文件压缩包（Linux / macOS / Windows，amd64 / arm64）。

### 一键体验完整闭环（零污染临时沙盒）

无论在本地电脑还是远程 Linux / SSH 终端，都可以直接运行以下命令，2 秒内完整验证 `init → stage apply → 模拟 JPEG+裁剪+AI 改键抄袭 → stage restore 零污染校验 → verify 2/2 命中 + HTML 报告 → seal check/inspect → audit 退出码 10`：

```bash
bash scripts/demo-closed-loop.sh
```

---

## 快速使用指南

### 1. 初始化游戏工程

进入你的游戏工程根目录（先确认目录存在）：

```bash
cd /path/to/your-game-project
gameseal init --project-id my-indie-game --engine unity   # engine: unity | godot | generic
```

该命令会生成：
- `gameseal.yaml`：不含任何秘密，**推荐提交到 Git**；
- `.gameseal.key`：256-bit 本地私钥（POSIX 强制 `0600`），已自动写入 `.gitignore`，**绝不提交**，请离线备份。

---

### 2. 启动离线本地 Web UI（支持简体中文 / English）

```bash
gameseal -C /path/to/your-game-project ui
```

常用参数：

```bash
gameseal ui --port 8765                # 固定 127.0.0.1:8765（便于 SSH 端口转发）
gameseal ui --no-open                  # 仅打印一次性 URL，不自动拉起浏览器
gameseal ui --log-file /tmp/gs.log     # 自定义持久化日志路径（默认写入系统 Cache 目录，零污染工程）
```

启动后终端会打印结构化启动日志：

```text
GameSeal Web UI v0.1
  Project   : /path/to/your-game-project (project_id=my-indie-game engine=unity)
  Key       : gsk:93b52c34a4ab
  Staging   : CLEAN
  URL       : http://127.0.0.1:8765/#token=<32hex>
  Log file  : ~/.cache/gameseal/webui.log
Press Ctrl+C to stop.
```

> **远程开发机 / SSH 无桌面环境如何打开 Web UI？**
> GameSeal 出于安全红线仅监听 `127.0.0.1`。若在远程 Linux / devbox 终端运行，请使用固定端口并在本机执行 SSH 隧道转发：
> ```bash
> # 1. 远程服务器：
> gameseal ui --port 8765 --no-open
> # 2. 本机终端：
> ssh -L 8765:127.0.0.1:8765 user@remote-host
> # 3. 本机浏览器打开终端打印的 http://127.0.0.1:8765/#token=...
> ```

Web UI 内置 5 大向导式离线工作区（支持右上角 `中 / EN` 语言切换、浅/深色主题、快捷键 `1`–`5`，且每个不可用按钮均有原因提示与反馈）：
1. **资产快处与导出（默认页）**：自动扫描工程内所有贴图与 JSON 配置表（标出 4 层闸自动跳过的法线/像素画/小图）；点击任意资产即可左右滑动看 **20× 差异热力图** 与 **JSON 浮点数前后 Diff**，直接下载**带水印成品 PNG / 20× 热力图 / 加料 JSON** 或**一键导出整包受保护 ZIP + `evidence.seal`**（绝不修改原文件）；
2. **加密发版向导（4 步零污染闭环）**：按 **① 发版前防解包体检 → ② 安全备份并暂存注入 → ③ 执行最后一步加密打包（含引擎专项清单与 `gameseal wrap` 托管命令） → ④ 一键安全还原并逐文件核验 SHA-256** 四步推进，打包完可一键下载最新 `evidence.seal`；
3. **加固与工具链（PRD §7 全家桶）**：集中展示 6 大内置纯 Go 库与 4 大外部编排轮子（**Obfuz**、**GDMaim + Godot PCK AES-256**、**blind_watermark**、**Mist / Glaze**）的实时就绪状态、许可证隔离标签与配置代码片段，内置 **Godot `.pck` 256-bit 加密密钥生成器**；
4. **维权取证中心**：批量拖入疑似抄袭贴图与被 AI 改过键名的 JSON，盲提取水印 + 计算 Level 2 $p$-value + 导出离线 HTML 维权报告，并管理本地 `evidence_*.seal` 存证保险箱（支持 AEAD 解密审阅与一键下载 `.seal`）；
5. **配置与运行日志**：在线校验编辑 `gameseal.yaml`（含外部 Provider 与 `build.command`），实时查看自动脱敏的服务端启动、API 与前后端报错日志。

---

### 3. 一键导出受保护资产（不改原文件）与一键托管打包（CLI / CI）

**场景 A：想先单独给几张立绘或整个素材目录加盲水印并直接拿走成品（零修改源工程）**

```bash
# 导出到目标目录或 .zip（附带 20× 热力图与对应 evidence.seal，源目录 100% 不动）
gameseal protect ./Assets -o ./protected-assets.zip --heatmap --build-id v1.0.0
```

**场景 B：发版前查看外部工具链与引擎加密打包清单**

```bash
gameseal doctor --json
```

**场景 C：推荐发版姿势 — 一条 `gameseal wrap` 全自动完成「体检 → 注入 → 加密打包 → 无论成败 100% 强制还原」**

```bash
# Unity IL2CPP + Obfuz 示例
gameseal wrap --build-id v1.0.0 -- Unity -batchmode -quit -executeMethod BuildScript.BuildRelease

# Godot 4 + PCK AES-256 + GDMaim 示例
gameseal wrap --build-id v1.0.0 -- godot --headless --export-release "Windows Desktop" build/game.exe
```

**场景 D：手动分步控制 Staging WAL 事务**

```bash
# 1) 构建前：加排他锁 → 按原哈希备份 → 注入盲水印与 JSON 金丝雀 → 生成 evidence_<build_id>.seal
gameseal stage apply --build-id v1.0.0 --commit "$(git rev-parse --short HEAD)"

# 2) 在 Unity / Godot 编辑器中执行最终加密打包...

# 3) 构建后（或崩溃后）：100% 幂等还原源工程并逐文件核验原 SHA-256（保留人工修改冲突，绝不触碰 .meta / .import）
gameseal stage restore

# 查看当前 Staging 锁状态
gameseal stage status --json
```

> 在 CI/CD 中无需 `.gameseal.key` 文件，直接通过平台 Secret 注入环境变量 `GAMESEAL_SECRET=gsk_v1_…` 即可；`gameseal wrap` 启动你的打包命令时会自动用 `SanitizedEnv` 剥离 `GAMESEAL_SECRET`，防止泄露给第三方构建脚本。

---

### 4. 发版前防解包体检

```bash
gameseal audit ./Build --engine unity --json
```

- 检查项：`.pdb`/`.mdb`/`dSYM` 调试符号、明文密钥/`.env`、残留 `.gameseal-staging`、Unity Mono (`Assembly-CSharp.dll`) 与 Obfuz 状态、Godot 未加密 `.pck` 与 GDMaim 状态。
- 发现高危泄漏时返回退出码 **`10`**（可直接阻断 CI 发版流水线）。

---

### 5. 事后维权取证比对与存证校验

```bash
# 对疑似抄袭图片、被 AI 改键名的 JSON 或整个目录执行盲提取 + 存证关联，并导出离线 HTML 证据报告
gameseal verify ./suspect_assets --report-html ./forensics-report.html --json

# 第三方无需私钥，离线校验存证包公开 SHA-256 完整性（与可选 RFC 3161 时间戳）
gameseal seal check ./evidence/evidence_v1.0.0.seal --json

# 开发者使用本地私钥解密查看存证明细
gameseal seal inspect ./evidence/evidence_v1.0.0.seal --json
```

- `gameseal verify` 未命中任何证据时返回退出码 **`20`**。
- 完整退出码（`0/1/2/3/4/10/20`）与 `--json` 标准信封规范见 [docs/cli-contract.md](docs/cli-contract.md)。

---

### 6. 引擎插件与只读 AI MCP Server

- **Unity UPM 插件**：在 Unity Package Manager 中通过本地路径添加 [plugins/unity/package.json](plugins/unity/package.json)，构建时自动触发 `stage apply` / `stage restore`（详见 [plugins/unity/README.md](plugins/unity/README.md)）。
- **Godot 4.x 插件**：将 [plugins/godot/addons/gameseal](plugins/godot/addons/gameseal) 复制到工程 `addons/gameseal` 并在 Project Settings 启用（详见 [plugins/godot/README.md](plugins/godot/README.md)）。
- **只读审计型 stdio MCP Server**：在支持 MCP 的 AI 客户端中配置启动命令：
  ```bash
  gameseal -C /path/to/your-game-project mcp
  ```
  暴露 4 个严格只读工具（`gameseal_status`、`gameseal_audit`、`gameseal_verify`、`gameseal_seal_check`），绝不读取或暴露私钥，绝不修改源码；配套 AI 技能见 [ai/SKILL.md](ai/SKILL.md)。

---

## 架构：单核三壳

```
                 ┌──────────── 外壳（极薄，严禁写核心逻辑）────────────┐
                 │  CLI  │  本地 Web UI (127.0.0.1)  │  Unity / Godot 插件  │  AI Skill / MCP │
                 └───────────────────────┬────────────────────────────┘
                                         ▼
       internal/core:  crypto · assets · watermark · canary · audit · evidence · forensics · staging
```

| 目录 | 职责 |
| --- | --- |
| [`cmd/gameseal`](cmd/gameseal) | 单二进制入口 |
| [`internal/core`](internal/core) | 全部算法：HKDF/ChaCha20、Glob 匹配、8×8 DCT + RS(16,8) 盲水印、JSON 金丝雀、泄漏审计、存证包、取证比对、WAL Staging |
| [`internal/cli`](internal/cli) · [`server`](internal/server) · [`mcp`](internal/mcp) | 三种外壳的后端 |
| [`internal/adapters`](internal/adapters) | Unity / Godot 专项审计与外部子进程编排（`SanitizedEnv` 隔离密钥与协议） |
| [`webui/`](webui) · [`plugins/`](plugins) · [`ai/`](ai) | `//go:embed` 离线前端、Unity/Godot 极薄钩子、AI 技能与安全清单 |
| [`test/e2e`](test/e2e) | 黑盒闭环端到端测试与只读夹具 |
| [`docs/`](docs/README.md) | 文档中心：设计文档、算法规范、存证格式、API、路线图、ADR |

---

## 路线图

| 阶段 | 状态 | 核心交付 |
| --- | --- | --- |
| **v0.1 单核闭环** | ✅ 已完成 | 纯 Go CLI + DCT/RS 盲水印 + JSON 金丝雀 + 泄漏审计 + `evidence.seal` + WAL Staging + 离线双语 Web UI |
| **v0.2 Unity + AI** | ✅ 已就绪 | Unity UPM 构建钩子、IL2CPP/Obfuz 审计、`SKILL.md` 与只读 stdio MCP |
| **v0.3 多引擎扩展** | ✅ 基础就绪 | Godot `EditorExportPlugin`、PCK/GDMaim 审计、外部子进程水印 Provider 接口 |
| **v1.0 全资产取证** | 🚧 规划中 | 音频盲水印、3D Mesh 顶点微扰指纹、批量自动化比对 |

详见 [docs/roadmap.md](docs/roadmap.md)。

---

## 参与贡献

欢迎 PR！请先阅读 [CONTRIBUTING.md](CONTRIBUTING.md)（DCO 签名、架构红线、测试卫生）、[AGENTS.md](AGENTS.md)（AI 编码代理规范）与 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。

```bash
make hooks   # 安装防私钥泄漏 / DCO 钩子
make check   # 本地跑一遍与 CI 相同的检查（fmt / vet / headers / secrets / test / e2e / verify-clean）
make webui   # 重新构建 webui/dist 离线前端
```

安全漏洞请通过 [SECURITY.md](SECURITY.md) 私密渠道报告。

## 许可证

[Apache License 2.0](LICENSE) © The GameSeal Authors. 第三方声明见 [NOTICE](NOTICE)。
编译进二进制的依赖仅限 MIT / BSD / Apache-2.0 / ISC；GPL 类外部工具仅以独立子进程方式编排。
