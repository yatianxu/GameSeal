# 开源库清单与许可证隔离策略

> 对应设计文档第七章。GameSeal 以 **Apache-2.0** 发布，为保障商业独立游戏零法务风险，严格执行许可证隔离红线。

---

## 1. 许可证隔离红线

1. **静态编译进 Go 二进制的库**：仅允许 **MIT / BSD-2-Clause / BSD-3-Clause / Apache-2.0 / ISC**。
2. **禁止链接的协议**：GPL / LGPL / AGPL / MPL / SSPL / EUPL 或无法识别的许可证。
3. **外部工具编排**：所有重型引擎工具或 Copyleft 协议项目，一律通过 `internal/adapters` 以**独立 CLI 子进程**调用，并通过 `adapters.SanitizedEnv` 隔离 `GAMESEAL_SECRET`。
4. **自动化门禁**：CI 的 `licenses` 任务运行 [scripts/check-licenses.sh](../scripts/check-licenses.sh)，自动检查 `linux` / `darwin` / `windows` 三个目标平台链接进 `./cmd/gameseal` 的全部直接与传递模块。

---

## 2. 内置 Go 依赖清单（均已引入 `go.mod`）

| 模块 | 许可证 | 集成方式 | 承担职责 |
| --- | --- | --- | --- |
| `golang.org/x/crypto` | BSD-3-Clause | 静态编译（零 CGo） | HKDF-SHA256 密钥派生与 ChaCha20 确定性伪随机流 |
| `golang.org/x/image` | BSD-3-Clause | 静态编译（零 CGo） | 配合标准库实现纯 Go 的 PNG / JPEG / WebP 编解码 |
| `gopkg.in/yaml.v3` | MIT / Apache-2.0 | 静态编译 | `gameseal.yaml` 严格模式解析与序列化 |
| `github.com/spf13/cobra` | Apache-2.0 | 静态编译 | CLI 子命令树、参数解析与补全 |
| `github.com/bmatcuk/doublestar/v4` | MIT | 静态编译 | `**/*.png` 跨平台递归 Glob 路径匹配 |
| `github.com/mark3labs/mcp-go` | MIT | 静态编译 | 只读审计型 stdio MCP Server |

完整传递依赖与归属声明见根目录 [NOTICE](../NOTICE)。

---

## 3. 外部编排工具清单（仅子进程 / Adapter 调用）

| 外部项目 | 许可证 | 集成方式 | 承担职责与接入阶段 |
| --- | --- | --- | --- |
| **Obfuz**（Unity） | MIT | 外部 Adapter（v0.2） | Unity IL2CPP/Mono 代码混淆与内存加密，GameSeal 审计接入状态与漏项 |
| **GDMaim**（Godot） | MIT | 外部 Adapter（v0.3） | Godot 4.5+ GDScript 导出混淆器，配合 `.pck` AES 加密 |
| **blind_watermark** | MIT | 外部 CLI Provider（v0.3） | 可选增强水印后端（DWT-DCT-SVD），满足极限抗旋转场景 |
| **Mist / Glaze**（可选） | 视版本（隔离） | 外部 CLI Provider（可选） | 可选视觉对抗扰动后端，通过独立子进程彻底隔离协议 |

---

## 4. 新增依赖审批清单

贡献者在 PR 中引入新 Go 模块时必须：

1. 确认模块纯 Go（支持 `CGO_ENABLED=0` 交叉编译）；
2. 本地执行 `go mod tidy && make licenses` 确认通过；
3. 更新 [NOTICE](../NOTICE) 中的依赖与许可证列表；
4. 若新增外部子进程编排工具，须确保调用时经过 `adapters.SanitizedEnv` 并补充测试。
