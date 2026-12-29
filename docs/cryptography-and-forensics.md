# 密码学、盲水印与金丝雀规范

> 对应设计文档第四章。所有嵌入逻辑严格遵循**柯克霍夫原则**：源码完全公开，零硬编码特征，全部选点与置乱均由本地私钥确定性派生。

---

## 1. 密钥管理与 HKDF-SHA256 域隔离派生

实现位置：[internal/core/crypto](../internal/core/crypto)。

- **主私钥（`MasterKey`）**：256-bit 真随机数，文本编码为固定前缀 `gsk_v1_` + 64 位小写十六进制字符。
  - 本地存储：`<project>/.gameseal.key`，POSIX 系统强制 `0600` 权限，加载时若群组/其他用户有任意权限直接拒绝（退出码 `3`）。
  - CI 注入：环境变量 `GAMESEAL_SECRET`（优先级高于本地文件）。
  - 防误提交：`gsk_v1_` 前缀仅供 pre-commit 与 CI 拦截扫描，**绝不写入游戏资产**。
  - 日志脱敏：`MasterKey.String()` / `GoString()` 仅输出不可逆截断 HMAC 指纹 `gsk:<12hex>`。
- **域隔离派生**：使用 `HKDF-SHA256(ikm=MasterKey, salt=project_id, info="gameseal/v1/<purpose>")` 派生 4 个 32 字节独立子密钥：

| 子密钥 | `info` | 用途 |
| --- | --- | --- |
| `K_wm` | `gameseal/v1/wm` | 图片频域盲水印选点与块置乱 |
| `K_canary` | `gameseal/v1/canary` | JSON 金丝雀抽样选点 |
| `K_tag` | `gameseal/v1/tag` | 20-bit 作者防伪签名 `author_tag` |
| `K_seal` | `gameseal/v1/seal` | `evidence.seal` 的 AES-256-GCM 加密密钥 |

- **跨平台确定性伪随机流**：统一采用 `ChaCha20`（`crypto.NewStream`）+ Lemire 无偏拒绝采样（`Intn`），确保 Windows / macOS / Linux、amd64 / arm64 生成比特级一致序列。
- **无文件名依赖设计**：`K_wm` 仅绑定 `project_id` 而不混入原文件名；具体资产身份（`asset_tag`）与构建批次（`build_tag`）直接写入水印载荷，确保抄袭者批量重命名贴图后仍可盲提取。

---

## 2. 纯 Go 频域盲水印（8×8 DCT + Reed-Solomon 纠错）

实现位置：[internal/core/watermark](../internal/core/watermark)。

### 2.1 64-bit 紧凑载荷与 RS(16,8) 纠错

总长 8 字节（大端序），经纯 Go `RS(16,8)` 编码为 128-bit（16 字节）码字，单份容错 4 字节，在整张贴图上平铺并采用软判决投票提取：

```
|  ver (4b)  |        author_tag (20b)        |   build_tag (16b)   |   asset_tag (16b)   |  crc8 (8b)  |
  bit 0..3              bit 4..23                  bit 24..39             bit 40..55          bit 56..63
```

- `ver`：载荷格式版本号（当前为 `1`，值域 `1..15`）。
- `author_tag`：`HMAC-SHA256(K_tag, "author-tag/v1/" || project_id)` 取高 20 bit。
- `build_tag`：构建批次号，对应 `evidence.seal` 内层 `build_tag`。
- `asset_tag`：资产身份编号，对应 `evidence.seal` 内层 `assets[].asset_tag`。
- `crc8`：前 7 字节的 CRC-8/SMBUS（多项式 `0x07`），快速过滤伪阳性。

### 2.2 游戏贴图 4 层防破坏闸

任何一层触发即安全跳过并记录 `GuardReason`，保障游戏渲染质量零劣化：

1. **命名与启发式拦截**：跳过 `*_normal.*`、`*_mask.*` 等后缀；并对切线空间法线贴图做像素启发式检测（超过 70% 不透明像素满足 `B > 200` 且 `R, G ∈ [96, 160]` 则跳过）。
2. **小图与像素画保护**：跳过任一边长 `< 128px` 或不透明唯一色数 `< 64` 色的像素画。
3. **Alpha 通道零污染**：仅在 YCbCr 亮度通道 `Y` 嵌入，Alpha 通道原样透传；且任意像素 `A < 250` 的 8×8 块直接跳过，彻底杜绝边缘黑边与半透明噪点。
4. **平滑区保护**：跳过亮度方差 $\sigma^2 < 12.0$ 的纯色/渐变平滑块，避免肉眼可见色块。

### 2.3 抗裁剪与画质保底

- **周期块映射**：`idx = HMAC(K_wm, bx mod T, by mod T) mod 128`。
- **抗非对齐裁剪**：提取时执行 64 个相位偏移（$8 \times 8$）搜索，结合 `author_tag` 与 `crc8` 锁定正确偏移。
- **PSNR 保底**：嵌入后自动计算 PSNR，默认要求 $\ge 38\text{ dB}$（可在 `gameseal.yaml` 配置 `[30, 60]`）；若不达标则自动降低嵌入强度重试或安全跳过。

---

## 3. JSON 金丝雀与抗 AI 改写取证

实现位置：[internal/core/canary](../internal/core/canary)。

### 3.1 双通道注入

- **通道 A（浮点微尾数，默认开启）**：由 `K_canary` 驱动确定性抽样 30% 的非关键浮点数（跳过整数以及 `id`、`version`、`timestamp`、`created_at`、`updated_at` 等敏感键），在相对误差 $< 10^{-4}$ 范围内微调末位小数以编码 64-bit 载荷，并将受控尾数记录入 `evidence.seal`。
- **通道 B（零宽字符，默认关闭）**：在长文本本地化表中稀疏插入 `U+200B` / `U+200C`。因部分游戏字体缺字会显示豆腐块，仅在开发者确认字体渲染正常后于 `gameseal.yaml` 显式开启。

### 3.2 双模式提取

1. **Level 1（结构化还原）**：直接按原 JSON 字段结构与 `K_canary` 还原 64-bit 载荷。
2. **Level 2（无键名统计比对，抗 AI 批量重命名字段）**：当抄袭者借助 AI 重写全部键名导致 Level 1 失效时，抽取疑似 JSON 中所有 4 位以上小数，与 `evidence.seal` 中记录的受控尾数集合求交集，计算二项分布巧合概率 $p$。当 $p < 10^{-9}$ 时给出极高置信度抄袭判定。
