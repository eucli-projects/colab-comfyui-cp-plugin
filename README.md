# ComfyUI × Colab Compute Pilot 场景插件仓（colab-comfyui-cp-plugin）

本仓库独立拥有 **ComfyUI × Colab** 垂直场景插件的全部源码、可复用领域模块与 GitHub Releases 分发资产；跨插件的纯静态目录索引由 [`eucli-projects/compute-pilot-plugins`](https://github.com/eucli-projects/compute-pilot-plugins) 仓库的 `catalog.json` 统一托管。

## 仓库分工

- **`eucli-projects/colab-comfyui-cp-plugin`（本仓）**：独立存放插件源码、模块单测、发布包装脚本以及本插件对应的 GitHub Releases（压缩包与 `SHA256SUMS.txt`）。
- **`eucli-projects/compute-pilot-plugins`（纯目录索引仓）**：仅维护全生态插件的 `catalog.json` 静态目录索引，供 Compute Pilot 客户端与宿主机插件商店 O(1) 直读。

## 目录导航

| 路径 | 职责说明 |
| :--- | :--- |
| `modules/colab/` | 独立可复用、带自动化单测的 Google Colab 多账号隔离池、硬件规格、算力通道、余额账本与网盘快照模块 |
| `modules/comfyui/` | 独立可复用、带自动化单测的 ComfyUI 推理客户端、模型清单、便携令牌与远端引导脚本模块 |
| `plugins/comfyui-colab/` | 组合上述模块的垂直场景插件实现、清单（`plugin.json`）与固定视口自托管控制台前端 |
| `cmd/comfyui-colab-plugin/` | 外置进程插件独立可执行体入口（遵循 Compute Pilot v1 回环 HTTP+JSON+NDJSON 协议） |
| [开发、验证与云端 CI](./docs/development.md) | `eucli-run` 分层验证动作、`ci-route` 云端 CI 路由与双平台 GitHub Actions 工作流说明 |
| [插件封装与发布流程](./docs/plugin-packaging.md) | 离线封装自检、版本号规则与调用无状态 `eucli-release` 发布至本仓 Release 并回写目录索引仓指南 |

## 独立开发与测试

```powershell
# 运行全仓竞态单元测试（验证模块独立性与场景插件装配）
go test -count=1 -race ./...

# 本地离线打包与实机自检（不触碰 GitHub）
node .dev-tools/release-plugin.mjs --offline-only

# 预演发布（含远端目录索引预检，不写入 GitHub）
node .dev-tools/release-plugin.mjs --dry-run
```
