> 归属：[开发工具区](../README.md)

# general-verification-tools：长期验证工具

本目录按测试主题存放 `colab-comfyui-cp-plugin` 的可独立直调验证原子，由仓根 `eucli-run.json`（及 `.dev-tools/run-action.sh`）的薄封装按动作名串行编排，并在本机与双平台云端 CI 共享同一入口。

## 原子清单

| 原子 | 入口 | 职责 |
| --- | --- | --- |
| [`verify-static-lint`](verify-static-lint/README.md) | `node .dev-tools/general-verification-tools/verify-static-lint/run.mjs` | Go 与 Python 双语言广义静态检查：主仓与 `.dev-tools` `golangci-lint`、`modules/` Python `ruff` 与零 `__pycache__` 污染 `py_compile` |
| [`verify-secret-scan`](verify-secret-scan/README.md) | `node .dev-tools/general-verification-tools/verify-secret-scan/run.mjs` | 静态密钥扫描：以仓根 `.gitleaks.toml` 依次扫描工作树、暂存区与全量历史，强制 `--redact` 脱敏 |
| [`verify-doc-check`](verify-doc-check/README.md) | `node .dev-tools/general-verification-tools/verify-doc-check/run.mjs` | 静态文档体检：基于 `edm` 校验死链、野文档、根 `README.md` 一跳直达硬门禁（`depth-exceeded`）与全部 Git 依赖锚点 |
| [`verify-ui-decoupling`](verify-ui-decoupling/README.md) | `node .dev-tools/general-verification-tools/verify-ui-decoupling/run.mjs` | 零第三方依赖真实无头浏览器（原生 CDP）端到端验收：验证插件控制台前后端解耦、切页恢复、模型异步追加下载、画廊分页与异常提示 |

## `eucli-run` 封装入口

| 封装 | 串行动作 | 用途 |
| --- | --- | --- |
| `verify-static` | `atom-static-lint` → `atom-secret-scan` → `atom-doc-check` → `atom-test-secret-scan` → `atom-test-governance` | 双语言静态检查、密钥扫描与自测、文档一跳门禁、治理契约单测（默认本机） |
| `verify-unit` | `atom-test-go-race` → `atom-test-devtools` → `atom-test-doc-check` | 主仓与 `.dev-tools` 竞态单测（含属性测试）与文档体检自测（默认本机） |
| `verify-fast` | `verify-static` → `verify-unit` | 快速全量本机闭环（不含无头浏览器 E2E） |
| `verify-all` | `ci-route`（默认路由至云端 CI） | 默认接管或触发双平台云端 GitHub Actions CI |
| `verify-all-local` | `verify-static` → `verify-unit` → `atom-ui-decoupling` | 纯本机离线兜底的全量验收（含无头浏览器 UI 解耦 E2E） |

在仓库根执行：

```powershell
eucli-run run colab-comfyui-cp-plugin verify-static
eucli-run run colab-comfyui-cp-plugin verify-unit
eucli-run run colab-comfyui-cp-plugin verify-fast
eucli-run run colab-comfyui-cp-plugin verify-all        # 默认走云端 CI
eucli-run run colab-comfyui-cp-plugin verify-all-local  # 本机兜底
```

Linux / macOS 可使用 `./.dev-tools/run-action.sh <动作名>` 执行同一批动作。

<!-- edm-dep: eucli-run.json @ 3be6ecaf0126 -->
