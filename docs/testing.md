# 测试策略与防污染机制

| 层 | 位置 | 运行 | 说明 |
| --- | --- | --- | --- |
| 单元测试 | `internal/**/_test.go` | `make test` | 三平台 + race，覆盖率写入 `$RUNNER_TEMP` |
| E2E | `test/e2e`（tag `e2e`） | `make e2e` | 编译真实二进制，黑盒驱动，三平台 |
| 仓库守卫 | `scripts/*.sh` | CI / pre-commit | 私钥、Staging、存证包、大文件、SPDX、许可证 |

## 五道防污染闸

1. **写入隔离**：单元测试只写 `t.TempDir()`；E2E 二进制编译到系统临时目录。
2. **夹具只读**：E2E 通过 `sandbox()` 复制 `testdata/` 到临时目录；CI 在 POSIX 上先 `chmod -R a-w test/e2e/testdata`，任何写入立刻报错。
3. **夹具哈希**：`TestMain` 在运行前后对 `testdata/` 计算 SHA-256 树哈希，不一致即整个套件失败。
4. **环境隔离**：`run()` 为每次调用重置 `HOME`/`USERPROFILE`/`XDG_*`，并清空 `GAMESEAL_SECRET`，测试不读写开发者本机配置。
5. **事后检查**：每个 CI 任务结束跑 `scripts/check-clean-tree.sh`：
   - `git status --porcelain --untracked-files=all` 必须为空；
   - 即便被 `.gitignore` 忽略，也不允许出现 `.gameseal.key`、`.gameseal-staging/`、`evidence_*.seal`、`*.tsr`。

另外 `scripts/check-secrets.sh` 阻止 `gsk_v1_<64hex>`、PEM 私钥、`.env`、> 1 MiB 文件入库（pre-commit 扫暂存区，CI 扫全部已跟踪文件）。

## 编写新的 E2E 用例

```go
func TestSomething(t *testing.T) {
    dir := sandbox(t, "generic_project")           // 复制夹具到临时目录
    env, code, out := run(t, dir, nil, "stage", "status")
    // 断言 env / code；不要直接触碰 testdata/
}
```

需要新夹具时在 `test/e2e/testdata/<name>/` 下新增，图片优先在测试中程序化生成。
