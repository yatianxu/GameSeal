# GameSeal 文档中心

本目录汇集 GameSeal 的设计基线、协议契约、算法规范、测试治理与路线图文档。

## 核心文档索引

| 文档 | 内容概要 | 适用对象 |
| --- | --- | --- |
| [design/GameSeal_Design_v0.1.pdf](design/GameSeal_Design_v0.1.pdf) | 技术与产品设计总方案 v0.1（权威原始 PRD） | 全体成员 |
| [architecture.md](architecture.md) | 单核三壳架构、模块依赖方向、隔离边界 | 开发者 / 评审者 |
| [cryptography-and-forensics.md](cryptography-and-forensics.md) | HKDF 域隔离、ChaCha20、8×8 DCT + RS(16,8) 盲水印、4 层贴图保护、JSON 金丝雀双模式 | 算法与核心开发者 |
| [evidence-format.md](evidence-format.md) | `evidence.seal` 三层防篡改信封、AAD 绑定、`seal_sha256`、离线 Git Tag 与 RFC 3161 时间锚定 | 开发者 / 取证审计方 |
| [staging-and-webui-api.md](staging-and-webui-api.md) | WAL 事务回滚状态机、原子替换与冲突保护、127.0.0.1 Web UI 安全模型与 REST API 规范 | 核心 / 前端 / 插件开发者 |
| [cli-contract.md](cli-contract.md) | CLI 子命令体系、`--json` 标准信封、分层退出码契约（公开 API） | 全体用户 / CI / AI |
| [configuration.md](configuration.md) | `gameseal.yaml` 字段定义与私钥加载优先级（`GAMESEAL_SECRET` / `.gameseal.key`） | 游戏开发者 |
| [dependencies-and-licensing.md](dependencies-and-licensing.md) | 开源库选型清单、许可证隔离红线与外部子进程编排规范 | 开发者 / 法务评估 |
| [testing.md](testing.md) | 单元测试、黑盒 E2E 与五道防仓库污染闸 | 开发者 / 贡献者 |
| [roadmap.md](roadmap.md) | Phase 1–4 迭代路线图与验收标准 | 维护者 / 贡献者 |
| [adr/](adr/README.md) | 架构决策记录（Architecture Decision Records） | 维护者 / 架构变更者 |

## 治理与协作文档（仓库根目录）

- [README.md](../README.md)：项目总览与快速开始
- [AGENTS.md](../AGENTS.md)：AI 编码代理工作规范
- [CONTRIBUTING.md](../CONTRIBUTING.md)：DCO 贡献者协议、架构红线、提交流程
- [GOVERNANCE.md](../GOVERNANCE.md)：角色权限、决策机制与发布节奏
- [SECURITY.md](../SECURITY.md)：安全漏洞私密披露流程与范围界定
- [CODE_OF_CONDUCT.md](../CODE_OF_CONDUCT.md)：社区行为准则
- [LICENSE](../LICENSE) · [NOTICE](../NOTICE) · [DCO](../DCO)
