# Godot 发版安全排查清单（PCK / GDMaim）

> 供 `gameseal audit`（v0.3）与 AI 助手发版前巡检使用。

## 高危项（阻断发版，退出码 `10`）

- [ ] **使用 Release 导出模板**：禁止携带 Debug 导出模板与远程调试端口。
- [ ] **启用 `.pck` 加密**：配置引擎原生 AES-256 `.pck` 加密并确保自定义编译的导出模板已正确注入密钥，避免 GDRE Tools 一键解包全部场景与脚本。
- [ ] **禁止明文密钥入包**：检查 `res://` 导出包含规则（`export_presets.cfg`），排除 `.gameseal.key`、`.gameseal-staging/`、`evidence_*.seal`、`.env*`。
- [ ] **Staging 锁已归位**：导出完成后确认 `.gameseal-staging/` 已清理，且所有 `*.import` 文件未被修改。

## 建议项（告警）

- [ ] **GDScript 混淆（GDMaim）**：Godot 4.5+ 推荐通过外部 Adapter 编排 GDMaim，混淆脚本标识符与字符串常量。
- [ ] **导出过滤器审查**：确认测试场景、开发期策划原表、未使用的原画未被打入 `.pck`。
- [ ] **存证归档**：发版后校验 `evidence_<build_id>.seal` 并将 `seal_sha256` 锚定到 Git Tag 或 RFC 3161 TSA。
