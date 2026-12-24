# ComfyUI × Colab Compute Pilot 场景插件仓（colab-comfyui-cp-plugin）

本仓库独立拥有 **ComfyUI × Colab** 垂直场景插件的全部源码、可复用领域模块与 GitHub Releases 分发资产；跨插件的纯静态目录索引由 [`eucli-projects/compute-pilot-plugins`](https://github.com/eucli-projects/compute-pilot-plugins) 仓库的 `catalog.json` 统一托管。

## 仓库分工

- **`eucli-projects/colab-comfyui-cp-plugin`（本仓）**：独立存放插件源码、模块单测、云端发布工作流（`.github/workflows/release.yml`）以及本插件对应的 GitHub Releases（压缩包与 `SHA256SUMS.txt`）。
- **`eucli-projects/compute-pilot-plugins`（纯目录索引仓）**：仅维护全生态插件的 `catalog.json` 静态目录索引，供 Compute Pilot 客户端与宿主机插件商店 O(1) 直读。

## 场景速查（先用现成工具，不另起炉灶）

- **改动验收**：统一走仓根 `eucli-run.json` 动作（轻检跑本机 `verify-static` / `verify-unit` / `verify-fast`，重型全量 `verify-all` 默认经 [ci-route](.dev-tools/ci-route/README.md) 走双平台云端 CI，离线或本机兜底用 `verify-all-local`；Linux/macOS 用 `.dev-tools/run-action.sh`）。
- **双语言静态检查**：直调 [verify-static-lint](.dev-tools/general-verification-tools/verify-static-lint/README.md) 一次完成 Go `golangci-lint`、`modules/` Python `ruff` 与零 `__pycache__` 污染的 `py_compile`。
- **界面前后端解耦与画廊验收**：直调 [verify-ui-decoupling](.dev-tools/general-verification-tools/verify-ui-decoupling/README.md) 在零依赖隔离无头浏览器沙箱内跑完 7 项端到端断言并落盘截图报告。

## 完整总目录

### 一、开发与发布专题（[文档总索引](docs/README.md)）

| 章节 | 干嘛的 | 什么时候翻阅 |
| --- | --- | --- |
| [开发、验证与云端 CI](docs/development.md) | `eucli-run` 分层验证动作、`ci-route` 云端 CI 路由、`run-action.sh` 与双平台 GitHub Actions 工作流 | 本地自检、触发云端 CI 或维护验证动作时 |
| [插件封装与发布流程](docs/plugin-packaging.md) | 源码与纯目录索引分离范式、双处版本同步规则、云端默认发布与可选本地发布指南 | 升版、预演或正式发布插件包时 |

### 二、开发工具与云端路由（[开发工具区](.dev-tools/README.md)）

| 工具 | 干嘛的 | 什么时候翻阅 |
| --- | --- | --- |
| [ci-route](.dev-tools/ci-route/README.md) | 重型验证默认云端 CI 路由器（防递归、绝不擅自推草稿、低频 30 秒接管，保留 `verify-all-local` 兜底） | 理解或排查 `verify-all` 云端路由行为时 |

### 三、自动化验证工具（[长期验证工具](.dev-tools/general-verification-tools/README.md)）

| 验证原子 | 干嘛的 | 覆盖边界 |
| --- | --- | --- |
| [verify-static-lint](.dev-tools/general-verification-tools/verify-static-lint/README.md) | Go + Python 双语言广义静态检查 | 主仓与 `.dev-tools` `golangci-lint`、`modules/` Python `ruff` 与零污染 `py_compile` |
| [verify-secret-scan](.dev-tools/general-verification-tools/verify-secret-scan/README.md) | 静态密钥扫描与负向反证自测 | 工作树、暂存区与全量历史 `gitleaks` 扫描（`--redact` 脱敏） |
| [verify-doc-check](.dev-tools/general-verification-tools/verify-doc-check/README.md) | 静态文档体检与负向反证自测 | 死链、野文档、根目录一跳直达硬门禁与锚点 `edm` 体检 |
| [verify-ui-decoupling](.dev-tools/general-verification-tools/verify-ui-decoupling/README.md) | 无头浏览器 UI 解耦 E2E 验收（真机） | 零依赖原生 CDP 验证非阻塞启动、切页恢复、异步追加模型、85 张画廊分页与异常推送 |

### 四、源码模块布局

| 路径 | 职责说明 |
| --- | --- |
| `modules/colab/` | 独立可复用、带自动化单测的 Google Colab 多账号隔离池、硬件规格、算力通道、余额账本与网盘快照模块 |
| `modules/comfyui/` | 独立可复用、带自动化单测的 ComfyUI 推理客户端、模型清单、便携令牌与远端引导脚本模块 |
| `plugins/comfyui-colab/` | 组合上述模块的垂直场景插件实现、清单（`plugin.json`）与固定视口自托管控制台前端 |
| `cmd/comfyui-colab-plugin/` | 外置进程插件独立可执行体入口（遵循 Compute Pilot v1 回环 HTTP+JSON+NDJSON 协议） |

## 独立开发、测试与发布

```powershell
# 运行全仓竞态单元测试（验证模块独立性与场景插件装配）
go test -count=1 -race ./...
```

- **发版前双处版本同步**：发版前必须同步更新 `plugins/comfyui-colab/plugin.json` 的 `version` 与 `internal/protocol/types.go` 的 `ServerVersion` 为同一严格三段式 SemVer，否则实机版本探针会报错中止。
- **发布平台说明**：CI 覆盖三平台（`windows-x86_64`、`linux-x86_64`、`linux-aarch64`）测试与编译验证，商店发布包当前面向 `windows-x86_64`。

### 默认方式（云端发布）

```powershell
# 预演发布（运行单测、构建产物并预检远端目录索引，不写入 GitHub）
gh workflow run release.yml -f plugin_id=comfyui-colab -f dry_run=true

# 正式发布至本仓 GitHub Releases 并原子更新 compute-pilot-plugins 的 catalog.json
gh workflow run release.yml -f plugin_id=comfyui-colab
```

工作流 `.github/workflows/release.yml` 底层调用 `eucli-projects/compute-pilot-release-workflows/.github/workflows/release-cp-plugin.yml@main`，组织公开仓自动继承 `INDEX_REPO_TOKEN`。

### 可选方式（本地发布）

仅在明确要求本地执行时，使用领域发布仓 `eucli-projects/compute-pilot-release-workflows`（通过 `--core <release-workflows>` 指向通用内核 `eucli-projects/release-workflows`）。本地直跑引擎前须先自行运行 `go test -count=1 ./...` 门禁；正式本地发布（去掉 `--dry-run`）须提前配置 `GITHUB_TOKEN` 与 `INDEX_REPO_TOKEN` 环境变量：

```powershell
# 1. 本地测试门禁
go test -count=1 ./...

# 2. 本地预演（不写入 GitHub）
node <compute-pilot-release-workflows>/bin/cp-release.mjs plugin --core <release-workflows> --repo . --id comfyui-colab --dry-run

# 3. 正式本地发布（去掉 --dry-run，须配置 GITHUB_TOKEN 与 INDEX_REPO_TOKEN 环境变量）
node <compute-pilot-release-workflows>/bin/cp-release.mjs plugin --core <release-workflows> --repo . --id comfyui-colab
```

<!-- edm-dep: eucli-run.json @ 3be6ecaf0126 -->
