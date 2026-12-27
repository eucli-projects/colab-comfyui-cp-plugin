> 归属：[开发工具总索引](../../README.md)

# `verify-python-lint`：嵌入 Python 脚本静态检查原子

对 `modules/` 下的嵌入远端 Python 脚本执行 `ruff` 规则检查（`--select E,F,B,BLE,SIM --ignore E501,BLE001`）与零 `__pycache__` 污染的 `python -m py_compile` 字节码语法校验（通过临时 `PYTHONPYCACHEPREFIX` 隔离）。

## 定位顺序与调用方式

严格遵循 `CLI 参数 > 环境变量（RUFF_BIN / PYTHON_BIN）> PATH` 查找外部工具，绝不硬编码宿主机路径；完整参数见 `go -C .dev-tools run ./cmd/verify-python-lint --help`。
