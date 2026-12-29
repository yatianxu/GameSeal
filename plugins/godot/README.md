# GameSeal Godot 4.x 导出插件

极薄的 Godot `EditorExportPlugin`（[addons/gameseal/gameseal_export_plugin.gd](addons/gameseal/gameseal_export_plugin.gd)），在 `_export_begin` 自动调用 `gameseal stage apply --json`，在 `_export_end` 自动调用 `gameseal stage restore --json`。

## 安装与使用

1. 确保本机已安装 `gameseal` 并在 `PATH` 中（或设置环境变量 `GAMESEAL_BIN`）。
2. 在 Godot 工程根目录运行：`gameseal init --project-id <id> --engine godot`。
3. 将本目录下的 `addons/gameseal/` 复制到你的 Godot 工程 `res://addons/gameseal/`。
4. 在 Godot 编辑器打开 **Project → Project Settings → Plugins**，启用 **GameSeal Export Hook**。
5. 正常导出游戏包体即可自动完成盲水印注入、存证生成与源工程还原（绝不触碰 `*.import`）。
