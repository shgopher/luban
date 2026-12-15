# 9.2 回源策略与回源率：可复现实证区

对应章节：[9.2 回源策略与回源率](../../../v2/L0-运行时底座/9-CDN与边缘/9.2-回源策略与回源率.md)。

## 跑法

```sh
# 原理版：无外部依赖，两个 Go 版本逐字一致
cd principle && go run main.go

# 生产版：本机（跑完自动删自建容器）
cd production && DELAY_MS=200 sh run.sh lock 18081
DELAY_MS=200 sh run.sh nolock 18082
DELAY_MS=200 sh run.sh nostale 18083

# 远程：保留自建容器，不删远程任何内容
KEEP=1 DELAY_MS=200 sh run.sh lock 18081
```

前置：Go 1.24+、Docker、curl、GNU xargs。镜像钉死为 `nginx:1.27.5-alpine`，digest `sha256:65645c7bb6a0661892a8b03b89d0743208a18dd2f3f17a54ef4b76fb8e2f2a10`。`DELAY_MS=200` 用来放大并发窗口；源站更快时，无合并模式可能只回源 2 次，这是计时差异，不是配置失效。

## 真实回显

- 原理版双端：`raw/principle-dual.txt`。本机 go1.27.1/darwin arm64 与远程 go1.24.5/linux amd64 输出逐字一致：A=12 次回源（100.0%）、B=1 次（8.3%）、C=1 次尝试 + 12 份旧副本、D=1 次尝试 + 12 个失败。
- 生产版本机：`raw/local-lock.txt`、`raw/local-nolock.txt`、`raw/local-nostale.txt`。
- 生产版远程：`raw/remote-lock.txt`、`raw/remote-nolock.txt`、`raw/remote-nostale.txt`（Ubuntu 24.04.1 / Go 1.24.5 / Docker 29.10.2）。

三组模式的关键数字：

| 模式 | 12 个并发后的源站计数 | 回源率 | TTL 过期 + 源站 503 | 回滚后 |
|---|---|---|---|---|
| `lock.conf`（合并 + 旧副本） | 1 | 8.3% | `200 / STALE` | `200 / EXPIRED`，源站计数 3 |
| `nolock.conf`（无合并） | 12 | 100.0% | `200 / STALE` | `200 / EXPIRED`，源站计数 14 |
| `nostale.conf`（无旧副本兜底） | 1 | 8.3% | `503 / EXPIRED` | `200 / EXPIRED`，源站计数 3 |

浮动项：容器名含 `RUN_ID`（取当前时分秒）、源站日志行号、回显里的绝对时间会变；判据是回源计数、HTTP 状态码与 `X-Cache-Status` 三列，不背容器名。

## 远程状态

远程只新建 `/root/luban-92-origin-pull-20261214/` 与三个 `luban92-*` 自建容器；`KEEP=1` 下未停止、未删除远程任何镜像、容器、目录或文件。用户提供的口令未使用、未落盘，SSH 走公钥 BatchMode。需要收尾时由用户确认后再处理这些自建产物。
