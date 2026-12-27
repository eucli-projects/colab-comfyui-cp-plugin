> 归属：[开发工具总索引](../../README.md)

# `verify-ui-decoupling`：无头浏览器前后端解耦 E2E 验收原子

零第三方依赖的真实无头浏览器端到端验收工具：通过原生 Node HTTP、RFC-6455 WebSocket 与 Chrome DevTools Protocol（CDP）启动本地隔离沙箱服务并加载真实插件控制台 `plugins/comfyui-colab/assets/ui/`（模块化 HTML / CSS / ES Modules），验证前后端生命周期解耦、模型异步追加下载、画廊分页与异常推送。

## 运行方式

在仓库根执行：

```powershell
node .dev-tools/cmd/verify-ui-decoupling/run.mjs
node .dev-tools/cmd/verify-ui-decoupling/run.mjs --evidence-dir <dir>
node --test .dev-tools/cmd/verify-ui-decoupling/verify-ui-decoupling.test.mjs
```

在 `eucli-run.json` 中分别登记为 `atom-ui-decoupling`（纳入 `verify-instances-local` 与双平台云端 CI）与 `atom-test-ui-decoupling`（纳入 `verify-unit`）。

## 参数

| 参数 | 说明 | 默认值 |
| --- | --- | --- |
| `--evidence-dir <dir>` | 指定截图与 `verify-ui-decoupling.report.json` 输出目录；显式传入时退出保留取证文件，仅清理临时浏览器配置目录 | 系统临时目录（退出整体清理） |
| `--browser-bin <path>` | 显式指定 Chrome / Edge 可执行文件（查找顺序：`--browser-bin` > `CHROME_BIN` > `EDGE_BIN` > Windows/Linux 常见路径） | 自动发现 |

## 7 项端到端断言

1. **非阻塞启动**：点击「启动 ComfyUI 实例」立即 `202 Accepted` 返回，卡片显示中文「启动准备中」且禁用打开按钮；
2. **切页不中断后台**：硬导航到 `about:blank` 彻底销毁前端 DOM / JS / WebSocket 后，后台开机状态完全存活；
3. **重返无缝恢复**：重新打开工作台后「启动准备中」卡片依然存在且 WebSocket 自动重连（落盘 `ui-decoupling-starting-restored.png`）；
4. **就绪与模型进度**：后台推送 WS `instances.updated`（`ready`）后自动切为「运行中」、开放「打开 ComfyUI」与「追加下载模型」，并渲染逐文件下载进度条（落盘 `ui-decoupling-ready.png`）；
5. **运行中追加模型**：点击「追加下载模型」勾选并下发 `202` 异步拉取请求，随后由 WS `models.progress` 更新至全部「已就绪」；
6. **画廊全量分页**：切换至「成品画廊」验证 85 张全量不截断，首批渲染 60 张并点击「加载更多」展开至全部 85 张（落盘 `ui-gallery-full.png`）；
7. **异步失败提示与零报错**：后台推送 WS `instance.start_failed` 后前端实时弹出红色错误提示条（落盘 `ui-decoupling-error-toast.png`），且全程零 `console.error`、零未捕获异常。

## 清理与退出码

- `finally` 块自动关闭 CDP 会话、终止无头浏览器子进程、关闭沙箱服务并清理临时目录（不污染源码树）。
- `0`：全部 7 项断言通过且零控制台错误/未捕获异常；`1`：缺少可用浏览器、任一断言超时或页面报错。
