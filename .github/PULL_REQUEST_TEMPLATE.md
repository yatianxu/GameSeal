## 变更说明 / What & Why

<!-- 关联 Issue：Closes #123 -->

## 变更类型
- [ ] feat 新功能
- [ ] fix 缺陷修复
- [ ] docs / test / ci / chore
- [ ] ⚠️ 破坏性变更（公开契约：载荷格式 / 存证包 / 退出码 / --json / gameseal.yaml / REST API）→ 已附 ADR

## 自查清单（CONTRIBUTING.md）
- [ ] 所有 commit 已 `git commit -s` 签署 DCO
- [ ] 核心逻辑只在 `internal/core/**`，外壳未写死算法（单核三壳）
- [ ] 未引入 GPL/LGPL/AGPL 等非宽松许可依赖（`make licenses`）
- [ ] 无硬编码嵌入特征；无私钥 / `gsk_v1_` / 未发布游戏素材进入代码、日志或夹具
- [ ] 测试只写 `t.TempDir()`；本地 `make check` 通过且工作区干净
- [ ] 已更新 CHANGELOG `Unreleased` 段（如用户可见）
- [ ] 新文件带 SPDX 头
