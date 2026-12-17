# 真实回显

- `principle-native.txt`：远程 Ubuntu 24.04.1 / Go 1.24.5 原生跑原理版。
- `principle-docker.txt`：远程 Docker `alpine:3.20` 跑静态二进制原理版（与上一份 diff 为空，三端逐字一致；本机 Go 1.27.1 同样一致）。
- `production-run.txt`：远程 Docker `mcr.microsoft.com/playwright:v1.49.1-jammy` 容器内 `run_all.sh` 的完整输出——四种现场 + 可退 + trace 清单，退出码 0/1/1/0/1。

墙体时间（如 `1 passed (13.1s)`）随机浮动；退出码、断言值、失败原因稳定可复现。
