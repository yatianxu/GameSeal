# 贡献指南 / Contributing to GameSeal

感谢你愿意为 GameSeal 出力！本文档是**所有后续协作者必须遵守的协作协议**。提交 PR 即表示你已阅读并同意以下全部条款。

- 行为准则：[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)
- 治理与决策：[GOVERNANCE.md](GOVERNANCE.md)
- 安全漏洞：**不要**开公开 Issue，见 [SECURITY.md](SECURITY.md)

---

## 1. 许可与贡献者协议（DCO）

GameSeal 使用 **Apache License 2.0**（见 [LICENSE](LICENSE)）。我们采用 **DCO（Developer Certificate of Origin 1.1）** 而非 CLA：

1. 你保留自己代码的版权；你的贡献按 Apache-2.0 入库（Apache-2.0 §5 "Submission of Contributions"）。
2. 每个 commit **必须**带 `Signed-off-by` 行，表示你同意 [DCO](DCO) 中的 (a)–(d) 条款：

   ```bash
   git commit -s -m "feat(watermark): add RS(16,8) encoder"
   # 生成：Signed-off-by: Your Name <you@example.com>
   ```
3. 签名必须使用真实姓名/常用署名与可联系邮箱。CI 中的 `DCO` 检查会拒绝未签名 commit。补签：`git rebase --signoff main && git push -f`。
4. 新增源文件须带文件头：
   ```go
   // Copyright 2026 The GameSeal Authors
   // SPDX-License-Identifier: Apache-2.0
   ```
5. **AI 辅助代码**：允许使用，但你必须理解并能解释每一行、对其承担 DCO 责任，且不得粘贴来源/许可不明的代码。

## 2. 架构红线（违反即拒绝合并）

来自设计文档《GameSeal 技术与产品设计总方案 v0.1》（[docs/design](docs/design/)）：

| 红线 | 具体要求 |
| --- | --- |
| 单核三壳 | 算法与审计逻辑只能放在 `internal/core/**`。`internal/cli`、`internal/server`、`internal/mcp`、`webui/`、`plugins/`、`ai/` 只做参数解析与展示。 |
| 许可证隔离 | 编译进二进制的依赖只允许 MIT / BSD / Apache-2.0 / ISC。GPL/LGPL/AGPL 工具只能经 Provider/Adapter **子进程**调用。CI `licenses` 任务强制检查。 |
| 源工程零污染 | 任何写入用户工程的操作必须经过 `internal/core/staging` 的 WAL 事务，并可幂等还原；严禁触碰 `.meta` / `.import`。 |
| 柯克霍夫原则 | 禁止硬编码嵌入特征（固定文件头、固定像素坐标、固定 JSON 键名）。所有位置由私钥经 HKDF 派生。 |
| 私钥不出本地 | 私钥不得出现在日志、`--json` 输出、Web UI/MCP 响应、测试夹具或 Git 历史中。 |
| 退出码契约 | `internal/exitcode` 中的值为公开 API，只增不改。见 [docs/cli-contract.md](docs/cli-contract.md)。 |

## 3. 开发流程

```bash
git clone https://github.com/yatianxu/GameSeal && cd GameSeal
make hooks     # 安装 pre-commit：拦截私钥 / staging 目录 / 存证包 / 大文件
make check     # = fmt-check + vet + lint + test + e2e + verify-clean（与 CI 一致）
```

需要 Go（版本以 `go.mod` 为准）。可选：`golangci-lint`。

### 分支与提交

- `main` 受保护，只接受 PR（squash merge），需 CI 全绿 + 至少 1 位 Maintainer 批准；触及 `internal/core/crypto`、`evidence`、`staging` 需 2 位。
- 分支命名：`feat/…`、`fix/…`、`docs/…`、`chore/…`。
- Commit 信息遵循 [Conventional Commits](https://www.conventionalcommits.org/)：`type(scope): subject`，scope 取包名（`watermark`、`canary`、`staging`、`cli`、`ci` …）。破坏性变更使用 `!` 并在正文写 `BREAKING CHANGE:`。
- 一个 PR 只做一件事；行为变化必须附测试；用户可见变化更新 [CHANGELOG.md](CHANGELOG.md) 的 `Unreleased` 段。

## 4. 测试卫生（防止污染仓库）

CI 在所有测试之后执行 `scripts/check-clean-tree.sh`：**只要测试让工作区多出/修改了任何文件，PR 就会失败。** 请遵守：

1. 单元测试只能写入 `t.TempDir()`；禁止写入包目录、仓库根或 `$HOME`。
2. 需要私钥时在运行时用 `crypto.GenerateKey` 生成；**永远不要**提交 `gsk_v1_` 开头的字符串。
3. E2E（`test/e2e`, build tag `e2e`）只通过 `sandbox()` 把 `testdata/` 复制到临时目录后操作；`TestMain` 会在前后对 `testdata/` 做哈希，任何字节变化都会让整个套件失败。
4. E2E 通过 `run()` 隔离 `HOME`/`XDG_*`/`GAMESEAL_SECRET`，不得依赖开发者本机状态。
5. 覆盖率、二进制等产物写到 `$RUNNER_TEMP` / `bin/` / `dist/`（已 `.gitignore`）。
6. 新增夹具图片需 < 512 KB，并说明来源与许可（建议程序生成）。

详见 [docs/testing.md](docs/testing.md)。

## 5. 版本与发布

- 语义化版本 SemVer；`v0.x` 期间 minor 可能包含破坏性变更，但会在 CHANGELOG 中显式标注。
- 路线图以设计文档第八章为准（v0.1 单核闭环 → v0.2 Unity+AI → v0.3 多引擎 → v1.0 全资产取证），通过 GitHub Milestones 跟踪。
- 只有 Maintainer 可以打 `v*` tag；tag 触发 `release.yml` 用 GoReleaser 构建并附 SHA256 校验和。

## 6. 报告问题与提议功能

- Bug：使用 Issue 模板，附 `gameseal version --json` 与最小复现（**不要附私钥或未发布的游戏素材**）。
- 新功能/算法变更：先开 Issue 讨论；涉及水印/金丝雀载荷格式、存证包格式、退出码等公开契约的，需提交 ADR 到 [docs/adr](docs/adr/)。
