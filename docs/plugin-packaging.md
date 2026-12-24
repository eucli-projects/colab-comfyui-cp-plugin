> 归属：[ComfyUI × Colab 场景插件仓总入口](../README.md)

# 插件封装与发布流程

本仓库严格遵循 **源码/Release 与纯目录索引分离范式**，由 Compute Pilot 领域发布仓 [`eucli-projects/compute-pilot-release-workflows`](https://github.com/eucli-projects/compute-pilot-release-workflows)（运行时拼装 Layer-1 通用内核 `eucli-projects/release-workflows`）承担构建、封装、自检与原子发布：

1. **源码与分发层（`eucli-projects/colab-comfyui-cp-plugin`）**：产出干净的独立插件二进制与清单 `plugin.json`，通过 `.github/workflows/release.yml` 编排测试与发布，并在本仓托管 GitHub Releases 资产；源码本身不含发布脚本与发布凭据。
2. **领域发布引擎层（`eucli-projects/compute-pilot-release-workflows`）**：
   - 在仓外临时目录完成交叉编译与确定性压缩封装，对源码树保持零污染；
   - 执行构建自检：校验三段式正式 SemVer（拒绝四段式开发号上架）、核对 `plugin.json` 字段与压缩包入口、生成 `SHA256SUMS.txt`；
   - 预检索引仓 `eucli-projects/compute-pilot-plugins` 的 `catalog.json` 严格递增版本 → 先上传本仓（`eucli-projects/colab-comfyui-cp-plugin`）GitHub Release 资产 → 原子更新索引仓 `main` 分支的 `catalog.json` 并维护 `versions` 历史快照（冲突自动重试，索引写入失败自动回滚 Release）。

## 发版前置与平台说明

- **双处版本号同步（强制）**：发版前必须同步更新两处版本号为同一严格三段式 SemVer（拒绝四段式开发号）：
  - `plugins/comfyui-colab/plugin.json` 的 `version`
  - `internal/protocol/types.go` 的 `ServerVersion`
  若两处不一致，发布引擎在实机版本探针校验时会直接报错中止。
- **发布平台说明**：CI 覆盖三平台（`windows-x86_64`、`linux-x86_64`、`linux-aarch64`）测试与编译验证；商店发布包当前面向 `windows-x86_64`。

## 默认方式（云端发布）

手动触发本仓的 `.github/workflows/release.yml`：

```powershell
# 1. 只读预演（完整单测、构建自检与远端目录索引预检，不写入 GitHub）
gh workflow run release.yml -f plugin_id=comfyui-colab -f dry_run=true

# 2. 正式发布到本仓 GitHub Releases 并原子更新 compute-pilot-plugins 的 catalog.json
gh workflow run release.yml -f plugin_id=comfyui-colab
```

工作流底层调用 `eucli-projects/compute-pilot-release-workflows/.github/workflows/release-cp-plugin.yml@main`，成品发布至本仓 GitHub Releases 并原子更新 `eucli-projects/compute-pilot-plugins` 的 `catalog.json`（组织公开仓自动继承 `INDEX_REPO_TOKEN`）。

## 可选方式（本地发布）

仅在明确要求本地执行时，使用领域发布仓 `eucli-projects/compute-pilot-release-workflows`（通过 `--core <release-workflows>` 指向通用内核 `eucli-projects/release-workflows`）。本地直跑引擎前须先自行运行 `go test -count=1 ./...` 门禁；正式本地发布（去掉 `--dry-run`）须提前配置 `GITHUB_TOKEN` 与 `INDEX_REPO_TOKEN` 环境变量：

```powershell
# 1. 先运行全仓测试门禁
go test -count=1 ./...

# 2. 预演本地构建、自检与目录索引校验（不写入 GitHub）
node <compute-pilot-release-workflows>/bin/cp-release.mjs plugin --core <release-workflows> --repo . --id comfyui-colab --dry-run

# 3. 正式本地发布（去掉 --dry-run；须配置 GITHUB_TOKEN 与 INDEX_REPO_TOKEN 环境变量）
node <compute-pilot-release-workflows>/bin/cp-release.mjs plugin --core <release-workflows> --repo . --id comfyui-colab
```
