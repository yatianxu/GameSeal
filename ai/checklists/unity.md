# Unity 发版安全排查清单（IL2CPP / Obfuz）

> 供 `gameseal audit`（v0.2）与 AI 助手发版前巡检使用。

## 高危项（阻断发版，退出码 `10`）

- [ ] **禁止使用 Mono 发布正式包**：确认 `Scripting Backend = IL2CPP`（防止 dnSpy 一键反编译完整 C# 源码）。
- [ ] **清理调试符号**：构建输出目录中不得残留 `*.pdb`、`*.mdb`、`_BackUpThisFolder_ButDontShipItWithYourGame/`。
- [ ] **关闭开发构建选项**：`Development Build = false`、`Script Debugging = false`、`Autoconnect Profiler = false`。
- [ ] **禁止明文密钥入包**：检查 `Resources/`、`StreamingAssets/`、`ScriptableObject` 与 JSON 配置中无 `.gameseal.key`、API Secret、私钥或测试 Token。
- [ ] **Staging 锁已归位**：发版后确认 `.gameseal-staging/` 不存在，源工程 `Assets/` 100% 还原且未触碰 `*.meta`。

## 建议项（告警）

- [ ] **IL2CPP 代码裁剪**：开启 `Managed Stripping Level ≥ Medium`，减少暴露符号面。
- [ ] **代码混淆（Obfuz）**：接入 Obfuz 对核心玩法程序集启用符号混淆、控制流平坦化与常量加密（通过外部 Adapter 编排）。
- [ ] **Addressables / AssetBundle 保护**：校验关键资源包未以完全未保护的明文形式暴露配置表。
- [ ] **存证归档**：生成 `evidence_<build_id>.seal` 后执行 `gameseal seal check`，并将 `seal_sha256` 写入发版 Git Tag 或申请 RFC 3161 时间戳。
