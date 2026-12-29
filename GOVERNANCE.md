# 项目治理 / Governance

## 角色

| 角色 | 权限 | 如何获得 |
| --- | --- | --- |
| **Contributor** | 提交 Issue / PR | 任何遵守 [CONTRIBUTING.md](CONTRIBUTING.md) 与行为准则的人 |
| **Reviewer** | 被 CODEOWNERS 指派评审特定目录 | 在该领域合并 ≥ 5 个有质量的 PR，由 Maintainer 提名 |
| **Maintainer** | 合并 PR、打 tag 发版、管理 Issue/Milestone | 长期活跃贡献，由现有 Maintainer 共识通过 |
| **Lead Maintainer** | 最终裁决、安全响应负责人 | 项目创始人；可通过 Maintainer 投票更替 |

## 现任 Maintainers

| GitHub | 角色 | 负责领域 |
| --- | --- | --- |
| [@yatianxu](https://github.com/yatianxu) | Lead Maintainer | 全部 |

> 新 Maintainer 加入时，通过 PR 同步更新本表与 [.github/CODEOWNERS](.github/CODEOWNERS)。

## 决策机制

1. **日常变更**：Lazy consensus —— PR 获得所需批准、CI 全绿、72 小时内无 Maintainer 反对即可合并。
2. **公开契约变更**（载荷/存证包格式、退出码、`--json` 信封、`gameseal.yaml` schema、REST API）：必须提交 ADR（[docs/adr](docs/adr/)），开放评议 ≥ 7 天。
3. **架构红线变更**（CONTRIBUTING §2）：需全部 Maintainer 同意。
4. 意见无法统一时由 Lead Maintainer 裁决，并在 ADR 中记录理由。

## 许可证与商标

- 代码以 Apache-2.0 发布，贡献者通过 DCO 签名确认授权，不转让版权；项目不会被重新授权为非开源许可。
- "GameSeal" 名称与 Logo 用于标识官方发行版；Fork 请使用不同名称以免混淆。

## 发布节奏

- 按设计文档路线图以 Milestone 驱动：`v0.1` 单核闭环 → `v0.2` Unity + AI → `v0.3` 多引擎 → `v1.0` 全资产取证。
- 安全修复可随时发布 patch 版本。
