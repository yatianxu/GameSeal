# webui

GameSeal 离线本地前端（Vite + React 19 + TypeScript + `lucide-react`），构建产物输出至 `webui/dist/` 并通过 [embed.go](embed.go) 的 `//go:embed all:dist` 直接内嵌进单个 Go 可执行文件。

## 特性与约束

- **100% 离线零 CDN**：所有图标与样式打包入本地构建，不发起任何外部网络请求。
- **双语国际化（i18n）**：内置 [src/i18n/](src/i18n) 支持简体中文（`zh-CN`）与英语（`en-US`）一键切换。
- **全控件状态反馈**：不可用按钮统一通过 `disabledReason` 展示悬浮说明、点击轻抖与 Toast 提示，杜绝静默无响应。
- **安全模型**：一次性 128-bit `session_token` 从 URL Hash 读取后立即擦除，所有 API 携带 `X-GameSeal-Token`；后端严禁返回私钥原文。
- **单核三壳**：前端不含任何算法逻辑，所有计算经 `/api/v1/*` 委托 `internal/core`。

## 本地开发与构建

```bash
cd webui
npm ci
npm run build   # 类型检查并重新生成 webui/dist/
```

根目录也可直接运行 `make webui`。
