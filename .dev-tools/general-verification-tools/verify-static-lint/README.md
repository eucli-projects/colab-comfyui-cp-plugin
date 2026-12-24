> 归属：[长期验证工具](../README.md)

# verify-static-lint：Go 与 Python 双语言广义静态检查原子

`verify-static-lint` 对 `colab-comfyui-cp-plugin` 执行一次性双语言静态检查，覆盖 Go 主仓与 `.dev-tools` 模块以及 `modules/` 下嵌入的远端 Python 脚本。任一步失败立即非零退出。

## 运行方式

在仓库根执行：

```powershell
node .dev-tools/general-verification-tools/verify-static-lint/run.mjs
```

在 `eucli-run.json` 中登记为 `atom-static-lint`，已纳入 `verify-static`、`verify-fast` 与 `verify-all-local`。

## 3 项静态检查

| 序号 | 检查项 | 实际命令 |
| --- | --- | --- |
| 1 | Go 广义静态检查（`golangci-lint v2`） | `golangci-lint config verify --config .golangci.yml` + 主仓 `golangci-lint run --config .golangci.yml --max-issues-per-linter=0 --max-same-issues=0 ./...` + `.dev-tools` `golangci-lint run --config ../.golangci.yml --max-issues-per-linter=0 --max-same-issues=0 ./...` |
| 2 | Python 嵌入脚本广义 Lint（`ruff`） | `ruff check --select E,F,B,BLE,SIM --ignore E501,BLE001 modules/` |
| 3 | Python 嵌入脚本语法编译校验（`py_compile`） | 递归收集 `modules/` 下全部 `.py` 文件执行 `python -m py_compile`（至少须存在 1 个 `.py` 文件），通过临时目录 `PYTHONPYCACHEPREFIX` 隔离字节码缓存并在 `finally` 彻底清理，保证源码树零 `__pycache__` 污染 |

## 工具定位顺序

按以下顺序解析所需可执行文件，找不到立即报错退出：

| 工具 | 环境变量覆盖 | 次选查找 |
| --- | --- | --- |
| `golangci-lint` | `GOLANGCI_LINT_BIN` | `PATH` → Windows 兜底路径 |
| `ruff` | `RUFF_BIN` | `PATH` → Windows 兜底路径 |
| `python` / `python3` | `PYTHON_BIN` | `PATH`（Linux 优先 `python3`） |

## 退出码

- `0`：3/3 项双语言静态检查全部通过。
- `1`：缺少依赖工具、`modules/` 未发现 Python 脚本或任一检查返回非零退出码。

<!-- edm-dep: .dev-tools/general-verification-tools/verify-static-lint/run.mjs @ 3be6ecaf0126 -->
