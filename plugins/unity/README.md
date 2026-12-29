# GameSeal Unity UPM 插件

极薄的 Unity Editor 构建钩子（[Editor/GameSealBuildHook.cs](Editor/GameSealBuildHook.cs)），打包前自动调用 `gameseal stage apply --json`，打包结束后自动调用 `gameseal stage restore --json`，并在 `AppDomain.DomainUnload` 注册异常回滚兜底。

## 安装与使用

1. 确保本机已安装 `gameseal` 并在 `PATH` 中（或通过环境变量 `GAMESEAL_BIN` 指定绝对路径）。
2. 在 Unity 工程根目录初始化配置：`gameseal init --project-id <id> --engine unity`。
3. 打开 Unity → **Window → Package Manager → + → Add package from disk...**，选择本目录的 `package.json`。
4. 正常点击 **Build** 即可自动完成零污染水印注入、存证生成与源工程还原（绝不触碰 `*.meta`）。
