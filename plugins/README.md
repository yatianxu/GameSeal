# plugins

极薄的引擎构建钩子，仅负责在导出/打包前后调用本地 `gameseal stage apply` 与 `gameseal stage restore`，**严禁包含任何核心算法**（单核三壳红线）。

| 目录 | 引擎 | 机制 | 状态 |
| --- | --- | --- | --- |
| [`unity/`](unity/README.md) | Unity 2021.3+ | UPM 包，`IPreprocessBuildWithReport` / `IPostprocessBuildWithReport` + `DomainUnload` 兜底 | ✅ 已就绪 |
| [`godot/`](godot/README.md) | Godot 4.x | `EditorExportPlugin`（`_export_begin` / `_export_end`） | ✅ 已就绪 |

所有 `.cs` 与 `.gd` 源文件必须携带 SPDX Apache-2.0 文件头。
