# 8.11 长连接与 WebSocket — 可复现示例

对应节：[8.11 长连接与 WebSocket](../../../v2/L0-运行时底座/8-网络/8.11-长连接与WebSocket.md)

两层演示都在这里：原理版是「退避 + 抖动 + 序号续传」的确定性账，生产版是真实 Nginx 代理 + gorilla/websocket 服务端与客户端跑出的回显。本机 Go 1.27.1（darwin/arm64）与远程 Go 1.24.5（linux/amd64，Ubuntu 24.04.1）逐字一致：原理版 sha1 `de630f93…`，生产版 sha1 `5032c692…`。

## 原理版：三笔账

```bash
cd principle && go run main.go
```

给定种子 7，不联网、不取系统时间：

- 退避账：attempt 1–6 的 raw / jitter / delay 六行，cap=8000ms 在乘抖动之后取，所以最大延迟就是 8000ms。
- 风暴账：10 个客户端同时断线，固定 1 秒重连 → 第 1 秒 10 次握手；指数退避 + 抖动 → 第 1 秒 6 次。
- 续传账：客户端已交付到 seq=4，续传点回退一格，服务端重发 3..8，客户端丢掉 4 并按序交付 5..8，最后交付=8。

输出：`principle/local-principle.txt` 与 `principle/remote-principle.txt`（逐字一致）。

## 生产版：真实握手、半开与续传

依赖钉死：`nginx:1.27.5-alpine`（镜像 ID `65645c7bb6a0`）、`github.com/gorilla/websocket v1.5.3`（go.sum 已锁）。

```bash
cd production
bash run.sh          # 默认宿主机端口 28081（正确）/ 28083（反例）
```

脚本自己构建 linux 二进制、启动一个自建容器（名字带时间戳）、跑完只删这个自建容器；`KEEP=1` 可保留。客户端在容器内连 8080/8081，宿主机端口只是映射，正文引用的是容器内端口。

原始回显：`raw/prod-local.txt` 与 `raw/prod-remote.txt`（逐字一致）。五段场景：

| 场景 | 关键回显 | 说明 |
|---|---|---|
| 原始握手 | `HTTP/1.1 101 Switching Protocols`、`Sec-WebSocket-Accept: s3pPLMBiTxaQ9kYGzzhZRbK+xOo=` | 固定 RFC 示例密钥，两端可逐字对拍 |
| 正常生命周期 | `PING probe` → `RECV seq:1..4` → `SILENT_CLOSE` → `RECONNECT last=3` → `DROP_DUP seq=4` → `RESUME seq:5..8` → `HEARTBEAT hb=9 ack=9` | 协议 ping/pong + 应用心跳 + 续传去重 |
| 失败路径一 | `HANDSHAKE_FAIL status=400` | 七层代理没转发 `Upgrade`/`Connection` |
| 失败路径二 | `HANDSHAKE_FAIL status=401` | 握手 token 无效，建连后没有第二次鉴权 |
| 可退 | `ROLLBACK status=101` | 换回正确代理端口与有效 token |

服务端日志（`HANDSHAKE 101`、`REPLAY from=1 to=8`、`REPLAY from=4 to=8`、`HALF_OPEN_DETECTED`、`UPGRADE_FAIL`）由 `start.sh` 写到容器内 `/var/log/ws-server.log`，脚本末尾摘录。

## 文件说明

- `principle/main.go` — 原理版三笔账；`principle/*-principle.txt` — 两端原样回显
- `production/server/main.go` — gorilla 升级、ping、历史消息回放、半开检测
- `production/client/main.go` — 原始握手、正常生命周期、两条失败路径、可退
- `production/nginx.conf`（8080 正确配置、8081 反例配置在同一文件）/ `start.sh` / `run.sh`
- `raw/prod-local.txt` / `raw/prod-remote.txt` — 两端原样回显

## 浮动说明

- 服务端日志里 `WRITE_FAIL` 与 `HALF_OPEN_DETECTED` 的先后取决于 goroutine 调度；正文只引用确定出现的行，不把顺序当结论。
- `REPLAY from=9 to=8` 表示续传点已是最后一条，没有需要补发的消息，不是错误。
- 示例把消息历史放在进程内存里，只为把续传账跑出来；真实网关要用共享存储，正文在边界段写明这一点。
