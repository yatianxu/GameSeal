# 分阶段迭代路线图（Roadmap）

> 对应设计文档第八章。每个阶段通过 GitHub Milestone 推进，必须满足验收标准方可打 tag 发布。

---

## Phase 1 · `v0.1` 单核闭环（当前阶段）

**核心交付物**：
- [x] Go 单仓库框架、CLI 契约（`--json` + 分层退出码）、`init`、`stage status`
- [x] `internal/core/crypto`：主私钥（`0600` / `GAMESEAL_SECRET`）、HKDF-SHA256 域隔离、ChaCha20 确定性流
- [x] `internal/core/assets`：`doublestar` 跨平台 Glob + `.meta`/`.import`/密钥硬编码保护
- [x] `internal/core/evidence`：`evidence.seal` 三层防篡改封装、`seal check` / `seal inspect`
- [x] `internal/server` + `webui/`：`127.0.0.1` 安全模型、Token/Host/Origin 防护、`//go:embed` 骨架
- [ ] `internal/core/watermark`：纯 Go 8×8 DCT + RS(16,8) 编解码 + 4 层贴图保护 + 64 相位抗裁剪搜索 + PSNR 自动降档
- [ ] `internal/core/canary`：JSON 浮点微尾数（通道 A）、零宽字符（通道 B）、Level 1 & Level 2 无键名二项分布 p-value 提取
- [ ] `internal/core/staging`：WAL `apply` / `restore` 原子替换（含 Windows 退避重试）与冲突保护
- [ ] `internal/core/audit`：通用发版产物泄漏扫描（`.pdb`、明文密钥、未加密包体等）
- [ ] `webui/`：体检 / 水印实验室（PSNR + 攻击模拟 + 20 倍热力图）/ 维权取证完整离线界面
- [ ] E2E 闭环用例：注入 → 模拟截图/JPEG 压缩/非对齐裁剪/AI 改键名 → 高置信度提取

**验收标准**：不装任何引擎插件即可跑通「注入 → 模拟截图/压缩攻击 → 高置信度提取证据」全链路，且源工程 100% 零污染。

---

## Phase 2 · `v0.2` Unity + AI

**核心交付物**：
- [ ] `plugins/unity/`：Unity UPM 极薄构建钩子（`IPreprocessBuildWithReport` / `IPostprocessBuildWithReport` 自动 Stage/Restore）
- [ ] `internal/adapters/`：Unity IL2CPP / Obfuz 专项审计规则
- [ ] `internal/mcp/`：补齐只读审计型 stdio MCP 工具（`gameseal_audit` / `gameseal_verify` / `gameseal_seal_check`）
- [ ] `ai/SKILL.md` 与 Unity 安全排查清单完善

**验收标准**：Unity 开发者点击 Build 无感完成防解包体检与盲水印注入，构建崩溃可自动回滚、源工程零改动。

---

## Phase 3 · `v0.3` 多引擎扩展

**核心交付物**：
- [ ] `plugins/godot/`：Godot `EditorExportPlugin`（衔接 GDMaim 与 `.pck` AES 加密）
- [ ] `internal/adapters/`：Godot 专项审计与外部水印 CLI Provider 接口（支持挂载 `blind_watermark`）
- [ ] 可选视觉对抗扰动 Provider 接口（独立子进程隔离）

**验收标准**：跨引擎核心复用率 > 80%，Godot 导出体验与 Unity 对齐。

---

## Phase 4 · `v1.0` 全资产取证

**核心交付物**：
- [ ] 音频盲水印模块
- [ ] 3D Mesh 顶点微扰指纹模块
- [ ] 疑似抄袭包体批量自动化比对与可导出独立维权证据报告

**验收标准**：覆盖 2D / 3D / 音频 / 配置表四类核心资产，形成完整的独立游戏防护与维权闭环。
