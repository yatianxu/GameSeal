# 安全策略 / Security Policy

GameSeal 是一个**安全与取证工具**，因此我们对漏洞格外重视。

## 支持的版本

| 版本 | 状态 |
| --- | --- |
| `main` / 最新 `v0.x` | ✅ 接收安全修复 |
| 更早版本 | ❌ |

## 报告漏洞

**请不要在公开 Issue / PR / Discussion 中披露漏洞。**

请使用 GitHub **Private vulnerability reporting**：仓库 → Security → *Report a vulnerability*。

请尽量提供：受影响版本（`gameseal version --json`）、复现步骤、影响评估，以及是否已被公开利用。

### 响应时间

- 3 个工作日内确认收到；
- 10 个工作日内给出初步评估；
- 修复后协调披露，默认 90 天披露期限，致谢报告者（如你愿意）。

## 范围内的典型问题

- 私钥（`.gameseal.key` / `GAMESEAL_SECRET`）或派生子密钥通过日志、`--json`、Web UI、MCP、存证包明文头等途径泄露；
- 本地 Web UI 的 CSRF / DNS Rebinding / 非 127.0.0.1 监听 / session token 绕过；
- `evidence.seal` AEAD 绑定或 `seal_sha256` 校验可被绕过、伪造或回滚；
- Staging 事务导致源工程被不可逆修改或备份丢失；
- 可在**不持有私钥**的情况下稳定检测/定位/去除水印或金丝雀的方法（算法级弱点）。

## 不在范围内

- 需要已持有私钥或本机管理员权限的攻击；
- 编排的第三方工具（Obfuz、GDMaim、blind_watermark 等）自身的漏洞——请向上游报告；
- "防解包无法 100% 阻止逆向"——这是设计上的已知前提（见设计文档第一章）。
