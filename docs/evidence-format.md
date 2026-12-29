# `evidence.seal` 加密存证规范

> 对应设计文档第五章 §5.2。实现位置：[internal/core/evidence](../internal/core/evidence)。

`evidence_<build_id>.seal` 在每次发版 `stage apply` 时生成，用于保存当前版本的资产指纹与金丝雀微调明细，是事后维权举证的核心证据包。

---

## 1. 文件结构（明文公开信封 + AES-256-GCM 密文 + 可选时间戳）

```json
{
  "magic": "GAMESEAL_EVIDENCE_V1",
  "project_id": "my-game",
  "build_id": "20261228-01",
  "created_at": "2026-12-28T12:00:00Z",
  "seal_sha256": "<64 lowercase hex>",
  "nonce": "<base64 12-byte GCM nonce>",
  "ciphertext": "<base64 AES-256-GCM ciphertext + 16-byte tag>",
  "rfc3161_tsr_b64": "<optional base64 DER-encoded RFC 3161 TimeStampResp>"
}
```

### 内层加密载荷（`Payload`，使用 `K_seal` 加密）

```json
{
  "git_commit": "8a82e5b",
  "key_fingerprint": "gsk:a1b2c3d4e5f6",
  "build_tag": 42,
  "assets": [
    {
      "rel_path": "Assets/Textures/hero.png",
      "asset_tag": 7,
      "original_sha256": "...",
      "protected_sha256": "...",
      "psnr": 41.2,
      "provider": "builtin-dct"
    }
  ],
  "canaries": [
    {
      "json_path": "$.monsters[0].speed",
      "original": 3.14159,
      "watermarked": 3.14161,
      "controlled_tail": "4161"
    }
  ]
}
```

> **安全边界**：外层明文信封与内层密文均**不包含**主私钥原文，仅保存脱敏指纹 `key_fingerprint`。

---

## 2. 三层防篡改校验机制

1. **第一层：AEAD 头部绑定（`Open`）**
   - 将 `magic + "\x00" + project_id + "\x00" + build_id + "\x00" + created_at` 拼接为 AES-256-GCM 的 AAD（附加认证数据）。
   - 篡改发布时间 `created_at`、项目名、批次号或密文任意 1 bit，即使同时重算了 `seal_sha256`，解密也会立刻认证失败（`ErrDecryptFailed`）。
2. **第二层：公开指纹 `seal_sha256`（`VerifyPublic`）**
   - 计算 `SHA-256(AAD || "\x00" || nonce || "\x00" || ciphertext)`。
   - **第三方（平台审核员、律师、司法鉴定机构）无需持有私钥**，即可通过 `gameseal seal check <file>` 独立验证外层头部与密文完整性。
3. **第三层：存在性时间证明（时间锚定）**
   - **纯离线模式**：发版时将 `seal_sha256` 写入带签名的 Git Tag 或外部公证记录。
   - **权威时间戳模式**：在 `gameseal.yaml` 配置 `evidence.rfc3161_tsa_url` 后，GameSeal **仅发送 32 字节的 `seal_sha256` 摘要**换取 CA 签名的 `.tsr` 令牌并嵌入 `rfc3161_tsr_b64`，**零源码、零资产上传**。

---

## 3. CLI 操作与退出码

- `gameseal seal check <file> [--json]`：离线校验公开 `seal_sha256`；若当前工程存在有效私钥，自动追加 AEAD 完整性验证。
- `gameseal seal inspect <file> [--json]`：使用本地私钥解密并展示 `assets` / `canaries` 明细。
- 注意：`evidence_*.seal` 与 `*.tsr` 默认列入 `.gitignore`，不建议提交到公开代码仓库，应随发布归档离线妥善保管。
