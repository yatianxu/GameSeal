# plugins

极薄的引擎构建钩子，只负责在构建前后调用 `gameseal stage apply` / `gameseal stage restore`，**不包含任何核心算法**。

| 目录 | 引擎 | 机制 | 计划 |
| --- | --- | --- | --- |
| `unity/` | Unity | UPM 包，`IPreprocessBuildWithReport` / `IPostprocessBuildWithReport` | v0.2 |
| `godot/` | Godot 4.x | `EditorExportPlugin` | v0.3 |

插件源文件同样需要 SPDX Apache-2.0 文件头。
