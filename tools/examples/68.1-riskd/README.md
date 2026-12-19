# 68.1-riskd：Redis + Go 风控决策服务（生产版）

[68.1 风控系统架构](../../../v2/L4-组件与技术/68-风控/68.1-风控系统架构.md) 的生产版示例：一个只用 Go 标准库的最小 HTTP 决策服务 `riskd`，用 Redis 8.10.2 存名单、窗口计数、开关、模型延迟配置和最小决策日志，演示正常决策、模型超时降级、Redis 不可用时的分入口失败策略，以及 `degrade` / `dryrun` / `normal` 回退开关。

## 构建与运行

Linux 上直接构建，或用 macOS 交叉编译出 Linux 二进制：

```bash
cd tools/examples/68.1-riskd
go build -o riskd .
# macOS 交叉编译 Linux 版：
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o riskd-linux-amd64 .
```

`run.sh` 会自动创建 Docker 网络、启动 `redis:8.10.2` 和 `alpine:3.20` 容器、灌入测试数据并发起全部请求，退出时用 `trap` 删除本轮创建的容器和网络（镜像保留复用）：

```bash
# 使用当前目录的 ./riskd（或 Linux 二进制）
./run.sh
# 或指定二进制 / 端口（端口冲突时）
RISKD_BIN=./riskd-linux-amd64 PORT=28081 ./run.sh
```

## 验证内容

- 正常决策：680 元支付放行、黑名单用户 `deny` 且名单短路、6800 元命中规则 `R2_AMOUNT_GT_5000` 与模型高分转 `review`、领券第 3 次命中限次规则 `deny`。
- 失败路径 1：把 `risk:cfg:model_delay_ms` 改为 250，模型 60ms deadline 后走规则兜底，`degraded=true`、`model_used=false`。
- 失败路径 2：`CLIENT PAUSE 3000` 暂停 Redis，登录 fail-open 放行并告警、大额支付转 `review`、小额支付放行、领券 fail-close 拒绝。
- 可退开关：`risk:switch:pay` 依次切 `degrade`（跳过模型）、`dryrun`（只记录建议动作、实际放行）、`normal`（恢复模型打分）。

## 原始输出

- `raw/00-env.txt`：远程验证机环境（Ubuntu、Docker 29.10.2、1 核、1968MB）。
- `raw/03-prod-local.txt`：本机 Docker 的完整稳定输出，正文响应时间采用这一份。
- `raw/03-prod-remote-noisy.txt`：远程 Ubuntu 的 Docker 运行输出；功能字段一致，但当时远程宿主负载约 25，`elapsed_ms` 被调度抖动拉高，作为远程可运行证据保留。
- `raw/04-cleanup.txt`：远程验证结束后清理容器、网络和 `/tmp/luban681*` 的回显。
