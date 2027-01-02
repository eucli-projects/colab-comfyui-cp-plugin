> 归属：[场景插件仓总入口](../README.md)

# `.dev-tools`：开发工具与治理隔离区

本目录基于 `eucli-test-base@0.11.1` 纯标准库 Go 零第三方依赖底座构建（外加本仓专属无头浏览器 E2E 验收原子 `verify-ui-decoupling` 与 `eucli-cf` 适配器 `adapter.toml`），与插件源码及正式发版链路物理隔离。产品代码禁止导入本目录；同级 `cmd/*` 工具禁止互相导入，公共能力全部沉淀在 [common/](common/README.md)。

## 目录导航

| 模块 / 命令 | 干嘛的 | 什么时候用 |
| --- | --- | --- |
| [common/](common/README.md) | 零依赖公共底座（自隔离、进程树、造数引擎、CI 路由、动作调度与预览原语） | 新增或扩展验证原子与业务造数主题时 |
| [cmd/run-actions/](cmd/run-actions/README.md) | 跨平台读取 `eucli-run.json` 顺序或有界并行编排薄封装动作 | 本地或云端 CI 触发组合验证入口时 |
| [cmd/ci-route/](cmd/ci-route/README.md) | 将重型验证默认路由到云端 CI（结束后自动归档日志）并保留离线本地兜底 | 触发 `verify-all` / `verify-instances` 时 |
| [cmd/ci-logs/](cmd/ci-logs/README.md) | 云端测试与发版运行日志本机 100 次滚动归档工具（`ci-logs-sync`） | 增量补拉最近 100 次云端日志与汇总索引用于定期复盘时 |
| [cmd/eucli-testdata/](cmd/eucli-testdata/README.md) | **推荐日常开发与排障使用**：测试数据即代码命令行工具（`list` / `generate` / `clean`） | 日常开发、联调、压测与复现缺陷外部目录注入隔离数据时 |
| [cmd/verify-doc-check/](cmd/verify-doc-check/README.md) | `edm` 严格一跳文档体检原子与双项负向反证 | 验证文档树零死链与一跳直达时 |
| [cmd/verify-secret-scan/](cmd/verify-secret-scan/README.md) | `gitleaks` 三模式脱敏密钥扫描原子与陷阱反证 | 验证工作区、暂存区与全历史零凭据泄露时 |
| [cmd/verify-static-lint/](cmd/verify-static-lint/README.md) | `gofmt` + `go build` + `go vet` + `golangci-lint` Go 静态检查原子 | 验证主仓与 `.dev-tools` Go 静态门禁时 |
| [cmd/verify-python-lint/](cmd/verify-python-lint/README.md) | 嵌入 Python 脚本 `ruff` + 零污染 `py_compile` 静态检查原子 | 验证 `modules/` 远端引导与看门狗 Python 资产时 |
| [cmd/verify-ssot/](cmd/verify-ssot/README.md) | 跨清单与插件双处版本号（`plugin.json` ↔ `ServerVersion`）一致性校验原子 | 校验版本单一事实源并核查跨边界一致性时 |
| [cmd/verify-lint-baseline/](cmd/verify-lint-baseline/README.md) | 递归多栈（Rust/TS/Python）严格 Lint 配置基线（`LINT-09/10/11`）与定制引导原子 | 核对多栈严格 Lint 配置与扩展覆盖时 |
| [cmd/verify-timeout-baseline/](cmd/verify-timeout-baseline/README.md) | 全仓 Go 与 JS/TS 一刀切硬编码超时基线（`AP-01`）与定制引导原子 | 拦截裸写硬编码超时字面量并核查超时设计时 |
| [cmd/verify-test-system/](cmd/verify-test-system/README.md) | 测试与治理体系合规元自检原子（含 `SIZE-01` 与 `CI-01`/`CI-02`） | 校验仓库测试体系自身是否遵守全部硬规范时 |
| [cmd/verify-isolation/](cmd/verify-isolation/README.md) | 自隔离会话、并发、锁/端口冲突与进程树清零验收原子 | 校验隔离底座与零污染承诺时 |
| [cmd/verify-testdata/](cmd/verify-testdata/README.md) | 造数目录与确定性/增量/守卫/回收验收及模板基线定制引导原子（含 `--static` 快检与 `--json`） | 校验测试数据生成器契约并在快检/全检中提醒接入真实业务造数主题时 |
| [cmd/verify-repro-build/](cmd/verify-repro-build/README.md) | 双目录独立缓存逐字节 SHA-256 可复现构建验收原子（默认验证 `cmd/comfyui-colab-plugin`） | 校验插件二进制可复现性与工作区零污染时 |
| [cmd/verify-benchmark/](cmd/verify-benchmark/README.md) | 预热多轮中位数/P95 与基线回归性能验收原子 | 验证绝对耗时上限或防止性能静默退化时 |
| [cmd/verify-ui-decoupling/](cmd/verify-ui-decoupling/README.md) | 无头浏览器 UI 前后端解耦 E2E 验收原子（零依赖原生 CDP，含 7 项断言与自测） | 验证插件自托管控制台非阻塞启动、切页恢复、异步模型拉取与画廊分页时 |
| `adapter.toml` | `eucli-cf` 空契约声明（本仓无固定开发端口需求） | 了解分支隔离适配规则时 |

## 按仓定制占位入口

以下适用于本 Go 插件仓的按仓定制入口默认未实现，通过 `verify-placeholders` 接入 `verify-instances-local`；运行即打印适用条件、补全方向与丢弃说明（均支持 `--json`）：

| 占位入口 | 对应场景 |
| --- | --- |
| [cmd/verify-functional/](cmd/verify-functional/README.md) | 功能正确性验证 |
| [cmd/verify-service-auth/](cmd/verify-service-auth/README.md) | 回环插件服务启动与鉴权访问隔离 |
| [cmd/verify-data-migration/](cmd/verify-data-migration/README.md) | 本地持久化数据迁移与故障恢复安全 |
| [cmd/verify-subprocess-safety/](cmd/verify-subprocess-safety/README.md) | SSH/子进程限流与进程树安全终止 |
| [cmd/verify-security-policy/](cmd/verify-security-policy/README.md) | 路径穿越、凭证与安全策略判定验证 |
| [cmd/verify-build-cache/](cmd/verify-build-cache/README.md) | 云端构建缓存配置与同仓互通 |
| [cmd/verify-path-centralization/](cmd/verify-path-centralization/README.md) | 路径与文件名函数化归口（去硬拼接） |

## 自测

```text
go -C .dev-tools test -count=1 ./...
node --test .dev-tools/cmd/verify-ui-decoupling/verify-ui-decoupling.test.mjs
```

<!-- edm-dep: .dev-tools/adapter.toml @ 7a4e968a6ea5 -->
