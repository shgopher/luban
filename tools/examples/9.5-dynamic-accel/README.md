# 9.5 动态加速：可复现实证区

对应章节：[9.5 动态加速：建连开销、连接复用、回源路径](../../../v2/L0-运行时底座/9-CDN与边缘/9.5-动态加速.md)。

## 跑法

```sh
# 原理版：无外部依赖，两个 Go 版本逐字一致
cd principle && go run main.go

# 生产版：本机（跑完自动删自建容器）
cd production && sh run.sh reuse 18094
sh run.sh noreuse 18095

# 远程：保留自建容器，不删远程任何内容
KEEP=1 sh run.sh reuse 18094
```

前置：Go 1.24+、Docker、curl、GNU xargs。镜像钉死为 `nginx:1.27.5-alpine`，digest `sha256:65645c7bb6a0661892a8b03b89d0743208a18dd2f3f17a54ef4b76fb8e2f2a10`。源站返回带时间戳的 JSON（天然不可缓存），用 `ConnState` 统计新建 TCP 连接数。

## 真实回显

- 原理版双端：`raw/principle-local.txt`、`raw/principle-remote.txt`。本机 go1.27.1/darwin arm64 与远程 go1.24.5/linux amd64 输出逐字一致（sha1 `60dc09ac…`）：直连单次 220ms、边缘单次 140ms、10 次累计直连不复用 2200ms → 边缘复用 950ms。
- 生产版本机：`raw/local-reuse.txt`、`raw/local-noreuse.txt`。
- 生产版远程：`raw/remote-reuse.txt`、`raw/remote-noreuse.txt`（Ubuntu 24.04.1 / Go 1.24.5 / Docker 29.10.2）。

两种配置的关键数字（13 请求 = 12 次测量 + 1 次探活）：

| 配置 | origin stats（新建TCP连接数 请求数） | 源站 503 | 源站 8s（超时） | 回滚后 |
|---|---|---|---|---|
| `reuse.conf`（keepalive 16 + HTTP/1.1） | 1 13 | 503 / X-Origin: down | 504 / 5.007s | 200 |
| `noreuse.conf`（HTTP/1.0 + Connection: close） | 13 13 | 503 / X-Origin: down | 504 / 5.019s | 200 |

第三条失败路径：源站 `echo close > /tmp/mode` 发 `Connection: close`，长连接被逐次关闭，新建连接数回涨，复用退化成不复用配置的表现。

浮动项：容器名含 `RUN_ID`（取当前时分秒）、源站 JSON 里的 `ts` 时间戳、nginx `ct=` 绝对值每台机器不同。判据只有两条——「新建连接数 / 请求数」比值（1/13 对 13/13）和 HTTP 状态码（200 / 503 / 504），不背具体时间戳。

## 远端状态

远程只新建 `/root/luban95-verify-20261214/` 与其中两个 `luban95-*` 自建容器；`KEEP=1` 下未停止、未删除远程任何镜像、容器、目录或文件。用户提供的口令未使用、未落盘，SSH 走公钥 BatchMode。需要收尾时由用户确认后再处理这些自建产物。
