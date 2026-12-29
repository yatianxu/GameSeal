# ADR-0001: 锁定的核心技术决策

- 状态：Accepted
- 日期：2026-12-28

## 背景

设计文档 v0.1 第三章锁定了 4 项核心决策，作为后续所有贡献的基线。

## 决策

1. **核心语言 Go**：交叉编译快、零依赖单文件、`//go:embed` 内嵌 Web UI；`CGO_ENABLED=0`。
2. **Unity 首发打透，Godot 紧随**。
3. **内置纯 Go 频域水印为主，外部 Provider 接口为辅**（如 blind_watermark，以子进程调用）。
4. **Apache-2.0 开源协议**；贡献采用 DCO 而非 CLA，降低协作门槛并保留贡献者版权。

## 后果

- 依赖必须为宽松许可（CI `licenses` 任务强制）。
- 修改以上任意一项需要新 ADR 并经全部 Maintainer 同意（见 GOVERNANCE.md）。

---

新增 ADR：复制本文件为 `NNNN-short-title.md`，状态取 `Proposed → Accepted / Rejected / Superseded by ADR-XXXX`。
