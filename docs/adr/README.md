# Architecture Decision Records (ADR)

所有影响公开契约（载荷位布局、`evidence.seal` 格式、退出码、`--json` 信封、`gameseal.yaml` schema、REST API）或架构红线的决策均记录在此。

## 索引

| 编号 | 标题 | 状态 | 日期 |
| --- | --- | --- | --- |
| [0001](0001-core-decisions.md) | 锁定的核心技术决策（Go / Unity 首发 / 内置纯 Go 水印 / Apache-2.0 + DCO） | Accepted | 2026-12-28 |

## 如何新增 ADR

1. 复制 [0000-template.md](0000-template.md) 为 `NNNN-short-title.md`；
2. 状态先设为 `Proposed`，随 PR 提交并按 [GOVERNANCE.md](../../GOVERNANCE.md) 开放评议 ≥ 7 天；
3. 合并前更新本索引表并将状态改为 `Accepted`。
