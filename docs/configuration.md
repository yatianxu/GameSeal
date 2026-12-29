# gameseal.yaml 配置

由 `gameseal init` 生成，**可以提交**到 Git（不含任何秘密）。解析使用严格模式：未知字段会报错（退出码 2）。

```yaml
version: 1
project_id: my-game          # ^[a-z0-9][a-z0-9._-]{2,63}$，参与密钥派生，发布后不要修改
engine: unity                # unity | godot | generic
assets:
  include: ["**/*.png", "**/*.jpg", "**/*.json"]
  exclude: ["**/*_normal.*", "**/*_mask.*", "**/*.meta", "**/*.import"]
watermark:
  enabled: true
  min_psnr: 38               # [30, 60]，不足自动降档
  provider: builtin-dct      # 可选：builtin-dct（默认纯 Go）或 blind_watermark（外部子进程）
canary:
  float_tail: true           # 通道 A：浮点微尾数
  zero_width: false          # 通道 B：零宽字符，确认字体无豆腐块后再开
evidence:
  output_dir: evidence
  rfc3161_tsa_url: ""        # 可选，仅发送 32 字节哈希
providers:                   # 可选：外部子进程编排（自动剥离 GAMESEAL_SECRET）
  blind_watermark_cmd: ""    # 例如：python3 scripts/providers/blind_watermark_bridge.py
  style_shield_cmd: ""       # 例如：Mist / Glaze CLI 路径
build:                       # 可选：允许 Web UI 发版向导第 3 步触发的显式打包命令
  command: ""
```

## 私钥

| 来源 | 优先级 | 说明 |
| --- | --- | --- |
| `GAMESEAL_SECRET` 环境变量 | 高 | CI 使用，存放于平台 Secret |
| `<project>/.gameseal.key` | 低 | 本地开发，POSIX 下必须 `0600` |

> 丢失私钥 = 无法再提取既有水印、无法解密既有存证包。请离线备份（如密码管理器）。
