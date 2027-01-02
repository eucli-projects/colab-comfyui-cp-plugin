# ComfyUI × Colab Compute Pilot 场景插件仓（colab-comfyui-cp-plugin）

本仓库独立拥有 **ComfyUI × Colab** 垂直场景插件的全部源码、可复用领域模块与 GitHub Releases 分发资产；跨插件的纯静态目录索引由 [`eucli-projects/compute-pilot-plugins`](https://github.com/eucli-projects/compute-pilot-plugins) 仓库的 `catalog.json` 统一托管。

## 仓库分工

- **`eucli-projects/colab-comfyui-cp-plugin`（本仓）**：独立存放插件源码、模块单测、基于 `eucli-test-base@0.11.1` 的测试与治理底座、云端发布工作流（`.github/workflows/release.yml`）以及本插件对应的 GitHub Releases（压缩包与 `SHA256SUMS.txt`）。
- **`eucli-projects/compute-pilot-plugins`（纯目录索引仓）**：仅维护全生态插件的 `catalog.json` 静态目录索引，供 Compute Pilot 客户端与宿主机插件商店 O(1) 直读。

## 场景速查（先用现成工具，不另起炉灶）

- **快速本地自检**：执行 `go -C .dev-tools run ./cmd/run-actions --root .. verify-fast`（或 `eucli-run run colab-comfyui-cp-plugin verify-fast`），一次跑完 Go/Python 静态检查、脱敏密钥扫描、文档体检、版本单一事实源、超时与元自检及全套单测。
- **全量与云端 CI 验收**：`verify-all` / `verify-instances` 默认经 [ci-route](.dev-tools/cmd/ci-route/README.md) 路由到双平台云端 CI；离线或本机兜底执行 `verify-all-local` / `verify-instances-local`。
- **界面前后端解耦与画廊验收**：直调 [verify-ui-decoupling](.dev-tools/cmd/verify-ui-decoupling/README.md) 在零依赖隔离无头浏览器沙箱内跑完 7 项端到端断言并落盘截图报告。

## 完整总目录

### 一、开发与发布专题（[文档总索引](docs/README.md)）

| 章节 | 干嘛的 | 什么时候翻阅 |
| --- | --- | --- |
| [开发、验证与云端 CI](docs/development.md) | `eucli-run` / `run-actions` 分层验证动作、`ci-route` 云端 CI 路由与双平台 GitHub Actions 工作流 | 本地自检、触发云端 CI 或维护验证动作时 |
| [插件封装与发布流程](docs/plugin-packaging.md) | 源码与纯目录索引分离范式、双处版本同步规则、云端默认发布与可选本地发布指南 | 升版、预演或正式发布插件包时 |

### 二、底座支撑与编排工具（[开发工具区](.dev-tools/README.md)）

| 模块 / 工具 | 干嘛的 | 什么时候翻阅 |
| --- | --- | --- |
| [共享支撑底座 (`common/`)](.dev-tools/common/README.md) | 零依赖公共支撑：自隔离会话、进程树回收、哨兵目录、零污染守卫、造数引擎、CI 路由与预览原语 | 扩展新验证原子、接入业务造数主题或编写隔离实机工具时 |
| [跨平台动作执行器 (`run-actions`)](.dev-tools/cmd/run-actions/README.md) | 读取 `eucli-run.json` 顺序或有界并行编排薄封装动作，防循环依赖并跨平台透传退出码 | 维护组合验证入口或排查动作调度时 |
| [云端 CI 路由器 (`ci-route`)](.dev-tools/cmd/ci-route/README.md) | 将 `verify-all` / `verify-instances` 默认路由到双平台云端 CI（跑完自动归档日志）并保留 `*-local` 兜底 | 调整云端验证路由、排查未推送拦截或离线兜底时 |
| [云端日志滚动档案 (`ci-logs`)](.dev-tools/cmd/ci-logs/README.md) | 增量拉取最近 100 次云端测试与发版完整日志、作业耗时与汇总索引，自适应单仓/多分支空间落点并自带局部忽略 | 定期复盘云端耗时瓶颈、偶发抖动与历史失败根因时 |
| [测试数据生成器 (`eucli-testdata`)](.dev-tools/cmd/eucli-testdata/README.md) | **推荐日常开发与排障首选**：测试数据即代码（必备基底 + 主题原子 + 预设 + 冻结故障样本），外部目录注入与安全回收 | 日常开发、联调、压测、复现缺陷生成隔离数据或扩展业务主题时 |

### 三、自动化验证原子（均可独立直调且自带自测/反证）

| 验证原子 | 干嘛的 | 覆盖边界 |
| --- | --- | --- |
| [静态文档体检 (`verify-doc-check`)](.dev-tools/cmd/verify-doc-check/README.md) | 封装无状态 `edm` 执行严格文档与一跳直达门禁 | 死链、野文档、一跳深度超限、依赖锚点与临时目录双项负向反证 |
| [静态密钥扫描 (`verify-secret-scan`)](.dev-tools/cmd/verify-secret-scan/README.md) | 封装 `gitleaks` 执行工作区/暂存区/全量历史脱敏扫描 | `.gitleaks.toml` 官方规则继承校验与运行时合成陷阱负向反证 |
| [Go 静态代码检查 (`verify-static-lint`)](.dev-tools/cmd/verify-static-lint/README.md) | 统一执行 `gofmt`、`go build`、`go vet` 与 `golangci-lint` v2 | 主仓与 `.dev-tools` Go 模块的编译/类型/广义 Lint 与导入隔离门禁 |
| [Python 静态检查 (`verify-python-lint`)](.dev-tools/cmd/verify-python-lint/README.md) | 检查 `modules/` 下嵌入远端 Python 脚本 | `ruff` 规则检查与零 `__pycache__` 污染的 `py_compile` 语法校验 |
| [单一事实源基线 (`verify-ssot`)](.dev-tools/cmd/verify-ssot/README.md) | 跨清单与插件双处版本号一致性校验及定制引导 | `plugins/comfyui-colab/plugin.json` ↔ `internal/protocol/types.go` 版本对账与跨边界检查清单 |
| [多栈 Lint 配置基线 (`verify-lint-baseline`)](.dev-tools/cmd/verify-lint-baseline/README.md) | 递归扫描并核对现存多栈严格 Lint 配置基线（`LINT-09/10/11`） | 嵌套子项目覆盖、无对应栈自动跳过与按仓定制引导 |
| [硬编码超时反模式基线 (`verify-timeout-baseline`)](.dev-tools/cmd/verify-timeout-baseline/README.md) | 全仓扫描非测试 Go 与 JS/TS 一刀切硬编码超时字面量（`AP-01`） | Go `http.Client.Timeout` / `context.WithTimeout`、JS/TS `AbortSignal.timeout` 拦截与定制引导 |
| [测试体系元自检 (`verify-test-system`)](.dev-tools/cmd/verify-test-system/README.md) | 校验仓库测试与治理体系是否遵守全部技术栈无关硬规范 | 导入与同级隔离、单文件行数上限（`SIZE-01`）、CI 并发与防重触发（`CI-01`/`CI-02`）、模板印记与洁净度 |
| [隔离与进程树自检 (`verify-isolation`)](.dev-tools/cmd/verify-isolation/README.md) | 以真实独立探针二进制验证多实例隔离与零污染契约 | 并发端口/数据隔离、锁与端口冲突拒绝、参数优先级、孙进程清零与零污染 |
| [测试数据基线与端到端验收 (`verify-testdata`)](.dev-tools/cmd/verify-testdata/README.md) | 通用基线 + 模板提示：校验 `eucli-testdata` 目录与全生命周期确定性契约，并提醒日常推荐用法及按仓接入业务主题 | `--static` 快速目录核验与模板提示接入 `verify-static`，全套确定性/追加/守卫/回收与零污染黑盒验收接入 `verify-instances-local` |
| [可复现构建验收 (`verify-repro-build`)](.dev-tools/cmd/verify-repro-build/README.md) | 双独立临时目录与独立缓存下核验插件二进制逐字节一致 | `./cmd/comfyui-colab-plugin` 静态可复现编译、`--version` 探针与工作区零污染 |
| [性能基准验收 (`verify-benchmark`)](.dev-tools/cmd/verify-benchmark/README.md) | 预热加多轮采样的中位数/P95 性能门禁原子 | 绝对耗时阈值与基线 JSON 回归退化双重门禁 |
| [UI 解耦 E2E 验收 (`verify-ui-decoupling`)](.dev-tools/cmd/verify-ui-decoupling/README.md) | 无头浏览器 UI 前后端解耦 E2E 验收（真机） | 零依赖原生 CDP 验证非阻塞启动、切页恢复、异步追加模型、85 张画廊分页与异常推送 |

### 四、按仓定制占位入口（运行即提示补全或删除）

| 占位入口 | 对应场景 | 处理方式 |
| --- | --- | --- |
| [功能正确性 (`verify-functional`)](.dev-tools/cmd/verify-functional/README.md) | 业务逻辑契约、异常分支、历史回归与属性/模糊测试 | 运行查看指引；就地补全后摘牌 |
| [服务启动与鉴权 (`verify-service-auth`)](.dev-tools/cmd/verify-service-auth/README.md) | 回环插件 HTTP/NDJSON 服务冷启动与 Bearer 鉴权隔离 | 运行查看指引；就地补全后摘牌 |
| [数据迁移与恢复 (`verify-data-migration`)](.dev-tools/cmd/verify-data-migration/README.md) | 本地持久化配置/账号/账本跨版本升级与局部损坏防护 | 运行查看指引；就地补全后摘牌 |
| [子进程安全与进程树 (`verify-subprocess-safety`)](.dev-tools/cmd/verify-subprocess-safety/README.md) | SSH 隧道与 Colab 子进程限流及整棵进程树清理 | 运行查看指引；就地补全后摘牌 |
| [安全策略判定 (`verify-security-policy`)](.dev-tools/cmd/verify-security-policy/README.md) | 路径穿越守卫、输入清洗与凭证隔离安全策略判定 | 运行查看指引；就地补全后摘牌 |
| [云端构建缓存互通 (`verify-build-cache`)](.dev-tools/cmd/verify-build-cache/README.md) | 核对日常 CI 与发版流的 Go 依赖/编译缓存互通 | 运行查看指引；就地落实后摘牌 |
| [路径与文件名函数化归口 (`verify-path-centralization`)](.dev-tools/cmd/verify-path-centralization/README.md) | 数据、配置、输出与工作流路径收敛到入口函数派生 | 运行查看指引；就地落实后摘牌 |

### 五、源码模块布局

| 路径 | 职责说明 |
| --- | --- |
| `modules/colab/` | 独立可复用、带自动化单测的 Google Colab 多账号隔离池、硬件规格、算力通道、余额账本与网盘快照模块 |
| `modules/comfyui/` | 独立可复用、带自动化单测的 ComfyUI 推理客户端、模型清单、便携令牌与远端引导脚本模块 |
| `plugins/comfyui-colab/` | 组合上述模块的垂直场景插件实现（按核心装配、实例生命周期、动作监护、HTTP 接口与模型下载拆分）、清单（`plugin.json`）与模块化固定视口自托管控制台前端 |
| `cmd/comfyui-colab-plugin/` | 外置进程插件独立可执行体入口（遵循 Compute Pilot v1 回环 HTTP+JSON+NDJSON 协议） |

## 独立开发、测试与发布

```powershell
# 运行全仓竞态单元测试（验证模块独立性与场景插件装配）
go test -count=1 -race ./...
```

- **发版前双处版本同步**：发版前必须同步更新 `plugins/comfyui-colab/plugin.json` 的 `version` 与 `internal/protocol/types.go` 的 `ServerVersion` 为同一严格三段式 SemVer（`verify-ssot` 静态门禁自动互检，否则实机版本探针会报错中止）。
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

<!-- edm-dep: eucli-run.json @ 7886f4e8dfc5 -->
