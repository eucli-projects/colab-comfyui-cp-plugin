> 归属：[文档总索引](README.md)

# 开发、验证与云端 CI

`colab-comfyui-cp-plugin` 基于 `eucli-repo-base@0.1.0` 与 `eucli-test-base@0.11.1` 纯 Go 零依赖底座，按“**轻量本机秒跑、重活 `verify-all` / `verify-instances` 默认走云端 CI、离线用 `*-local` 兜底**”分层编排验证入口，所有动作以仓库根 `eucli-run.json` 为单一事实源，并由纯 Go 跨平台执行器 [`.dev-tools/cmd/run-actions`](../.dev-tools/cmd/run-actions/README.md) 统一调度。

## 动作分层（`eucli-run` / `run-actions`）

```powershell
# 轻量入口（默认本机运行；跨平台均可直调 run-actions）
eucli-run run colab-comfyui-cp-plugin verify-static     # Go/Python 静态检查 + 密钥扫描 + 文档体检 + SSOT + Lint/超时基线 + 元自检 + 生命周期静态契约
eucli-run run colab-comfyui-cp-plugin verify-unit       # Go 全仓竞态单测 + .dev-tools 单测 + UI 沙箱单测
eucli-run run colab-comfyui-cp-plugin verify-fast       # verify-static + verify-unit（不含隔离实机与无头浏览器 E2E）

# 重型验收入口（默认通过 ci-route 路由到双平台云端 CI；未提交或未推送时拦截并给出指引）
eucli-run run colab-comfyui-cp-plugin verify-instances  # 默认走云端 CI（对应离线兜底：verify-instances-local）
eucli-run run colab-comfyui-cp-plugin verify-all        # 默认走云端 GitHub Actions CI（低频 30 秒接管，已绿 SHA 秒级复用）

# 本机兜底入口（离线或在当前机器显式执行全量静态、测试、隔离/造数/可复现构建/基准与 UI 解耦 E2E）
eucli-run run colab-comfyui-cp-plugin verify-all-local  # verify-static + verify-unit + verify-instances-local

# 跨平台直调等价命令（Windows / Linux / macOS 统一）
go -C .dev-tools run ./cmd/run-actions --root .. --list
go -C .dev-tools run ./cmd/run-actions --root .. verify-fast
go -C .dev-tools run ./cmd/run-actions --root .. verify-all-local

# 只读 CI 查询与日志归档（低频友好，严禁高频轮询）
eucli-run run colab-comfyui-cp-plugin ci-status         # 查看最近 5 次云端 CI 状态
eucli-run run colab-comfyui-cp-plugin ci-watch -- <id>  # 按 30 秒间隔跟踪指定 CI Run（透传退出码）
eucli-run run colab-comfyui-cp-plugin ci-logs-sync      # 增量拉取最近 100 次云端测试与发版完整日志至本机滚动档案
```

所有 `atom-*` 底层原子均可单独直调；`verify-all` 与 `verify-instances` 经 [`.dev-tools/cmd/ci-route`](../.dev-tools/cmd/ci-route/README.md) 路由到云端 CI，内置防递归守卫（检测到 `GITHUB_ACTIONS=true` 或 `CI=true` 立即以退出码 `2` 拦截），与 `.github/workflows/ci.yml` 互不嵌套。

## 双平台云端 CI

[`.github/workflows/ci.yml`](../.github/workflows/ci.yml) 在 `ubuntu-latest` 与 `windows-latest` 上统一执行 `go -C .dev-tools run ./cmd/run-actions --root .. verify-all-local`（从不调用默认走云端的 `verify-all`）：

- **Verify**：主模块与 `.dev-tools` 模块的 `gofmt` / `go build` / `go vet` / `golangci-lint`（各自版本化 `.golangci.yml` v2）、Python `ruff` 与零污染 `py_compile`、`gitleaks` 脱敏密钥扫描、`edm` 文档体检、`verify-ssot`（含 `plugin.json` ↔ `ServerVersion` 双处版本同步校验）、`verify-lint-baseline`、`verify-timeout-baseline`（`AP-01`）、`verify-test-system`（含 `SIZE-01` 与 `CI-01`/`CI-02`）、主模块与 `.dev-tools` 单测、隔离/造数/可复现构建（`./cmd/comfyui-colab-plugin`）/基准验收，以及无头浏览器 UI 解耦 E2E 验收；Linux 侧额外执行 `.dev-tools` `-race` 竞态检测。
- **Doc Check**：[`.github/workflows/doc-check.yml`](../.github/workflows/doc-check.yml) 独立调用可复用工作流 `eucli-projects/eucli-doc-manager/.github/workflows/reusable-doc-check.yml@main` 执行全仓文档门禁（纯文档改动仅触发本工作流，跳过重型 CI）。
- **Build**：交叉构建并上传 `windows-x86_64`、`linux-x86_64`、`linux-aarch64` 三平台的 `comfyui-colab-plugin` 可复现二进制产物。

<!-- edm-dep: eucli-run.json @ fccf722424fa -->
<!-- edm-dep: .github/workflows/ci.yml @ 800eca2459a1 -->
