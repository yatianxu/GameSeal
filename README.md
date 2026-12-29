# GameSeal

[![CI](https://github.com/yatianxu/GameSeal/actions/workflows/ci.yml/badge.svg)](https://github.com/yatianxu/GameSeal/actions/workflows/ci.yml)
[![E2E](https://github.com/yatianxu/GameSeal/actions/workflows/e2e.yml/badge.svg)](https://github.com/yatianxu/GameSeal/actions/workflows/e2e.yml)
[![License: Apache-2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![DCO](https://img.shields.io/badge/DCO-required-green.svg)](CONTRIBUTING.md#1-许可与贡献者协议dco)

> 面向独立游戏的**开源、离线、零污染**防解包编排与盲水印取证工具链。

GameSeal 不靠"提示词"让抄袭者的 AI 停手，而是用两道硬防线对抗"解包 + AI 洗稿 / 换皮"：

1. **事前加固**：发版前审计明文配置与调试符号，编排 Obfuz / GDMaim / 引擎原生加密，废掉一键通用解包器。
2. **事后取证**：构建期注入**密钥驱动**的频域盲水印与 JSON 数据金丝雀，留存带时间戳的 `evidence.seal`，被抄后可无原图提取、统计举证。

> [!NOTE]
> **v0.1 单核闭环已完成**（纯 Go 8×8 DCT + RS(16,8) 盲水印、JSON 金丝雀 Level 1/2、WAL 零污染暂存回滚、防解包审计、`evidence.seal` 三层存证、离线 5 工作区 Web UI），并已就绪 v0.2 Unity UPM 钩子 + 只读 MCP 与 v0.3 Godot 导出插件 / 外部水印 Provider。

## 架构：单核三壳

```
                 ┌──────────── 外壳（极薄，严禁写核心逻辑）────────────┐
                 │  CLI  │  本地 Web UI (127.0.0.1)  │  Unity / Godot 插件  │  AI Skill / MCP │
                 └───────────────────────┬────────────────────────────┘
                                         ▼
       internal/core:  crypto · assets · watermark · canary · audit · evidence · staging
```

| 目录 | 职责 |
| --- | --- |
| [`cmd/gameseal`](cmd/gameseal) | 单二进制入口 |
| [`internal/core`](internal/core) | 全部算法：HKDF/ChaCha20、Glob 匹配、DCT 盲水印、金丝雀、泄漏审计、存证包、WAL Staging |
| [`internal/cli`](internal/cli) · [`server`](internal/server) · [`mcp`](internal/mcp) | 三种外壳的后端 |
| [`internal/adapters`](internal/adapters) | Unity / Godot 外部工具编排（子进程，许可证与环境变量隔离） |
| [`webui/`](webui) · [`plugins/`](plugins) · [`ai/`](ai) | `//go:embed` 离线前端、引擎插件、AI 技能 |
| [`test/e2e`](test/e2e) | 黑盒端到端测试与只读夹具 |
| [`docs/`](docs/README.md) | 文档中心：设计文档、算法规范、存证格式、API、路线图、ADR |

详见 [docs/README.md](docs/README.md) 与设计文档 [docs/design/GameSeal_Design_v0.1.pdf](docs/design/GameSeal_Design_v0.1.pdf)。

## 快速开始

```bash
go install github.com/yatianxu/GameSeal/cmd/gameseal@latest   # 或从 Releases 下载单文件

cd /path/to/your-game
gameseal init --project-id my-game --engine unity
#  → gameseal.yaml（可提交）
#  → .gameseal.key（0600，已自动加入 .gitignore，绝不提交）
gameseal stage status --json
```

CI 中通过环境变量注入私钥：`GAMESEAL_SECRET=gsk_v1_…`（使用 CI 平台的 Secret 功能）。

所有命令支持 `--json` 标准信封与分层退出码，见 [docs/cli-contract.md](docs/cli-contract.md)。

## 路线图

| 阶段 | 交付 |
| --- | --- |
| **v0.1 单核闭环** | 纯 Go CLI + 图片盲水印 + JSON 金丝雀 + 泄漏审计 + `evidence.seal` + WAL Staging + 本地 Web UI |
| v0.2 Unity + AI | UPM 构建钩子、Obfuz/IL2CPP 审计、SKILL.md 与只读 MCP |
| v0.3 多引擎 | Godot EditorExportPlugin、外部水印 Provider |
| v1.0 全资产取证 | 音频水印、3D Mesh 指纹、批量比对与维权报告 |

详见 [docs/roadmap.md](docs/roadmap.md)。

## 参与贡献

欢迎 PR！请先阅读 [CONTRIBUTING.md](CONTRIBUTING.md)（DCO 签名、架构红线、测试卫生）、[AGENTS.md](AGENTS.md)（AI 编码代理规范）与 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。

```bash
make hooks   # 安装防私钥泄漏 / DCO 钩子
make check   # 本地跑一遍与 CI 相同的检查
```

安全问题请走 [SECURITY.md](SECURITY.md) 私密通道。

## 许可证

[Apache License 2.0](LICENSE) © The GameSeal Authors. 第三方声明见 [NOTICE](NOTICE)。
编译进二进制的依赖仅限 MIT / BSD / Apache-2.0；GPL 类工具只以独立子进程方式编排。
