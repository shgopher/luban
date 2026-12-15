# 13.2 DDoS 防护 · 可复现证据

对应正文：[13.2 DDoS 防护](../../v2/L0-运行时底座/13-基础设施安全/13.2-DDoS防护.md)。

## 原理版（无外部依赖）

```bash
go run principle/main.go
```

- 本机：macOS 15.6 / Go 1.27.1，输出见 `raw-local.txt`。
- 远程：Ubuntu 24.04.1 LTS / Go 1.24.5，输出见 `raw-remote.txt`。
- 两端 `diff` 无差异。程序不用时间、随机数、外部包；输出只由输入常量决定。
- 手算：`1000 = 800 攻击 + 200 正常`；攻击用 200 个 IP 轮换，每个 IP 4 次（阈值 5 不触发）；配额 950 放过 `760 攻 + 190 正`；人机校验放过攻击序号 100…700 共 7 个，误杀正常序号 100 一个；配额外误杀正常 10 个，合计 11 个。

## 生产版（真实 HTTP 服务 + Linux 内核）

远程机器：Ubuntu 24.04.1 LTS，内核 6.8.0-48-generic，Go 1.24.5，curl 8.5.0，1 vCPU / 2 GiB。

```bash
mkdir -p /root/luban-13.2-prod
# 把 server.go 与 drill.sh 传到该目录后：
cd /root/luban-13.2-prod
go build -o server server.go
bash drill.sh
```

完整回显见 `raw-production.txt`。关键结果：

| 阶段 | 命令要点 | 真实回显 |
|---|---|---|
| 轮换 IP 打按 IP 限流接口 | 5 个不同 `X-Forwarded-For` | `5 200` |
| 同一 IP 连打 | 同一 `X-Forwarded-For` 5 次 | `2 200` + `3 429` |
| 接口配额 | 25 次轮换 IP 打 `/api/search` | `20 200` + `5 429` |
| 白名单退路 | 带 `X-Whitelist-Key: drill-2026` | `3 200` |
| 429 响应头 | `curl -D -` | `Retry-After: 60`、`X-Block-Reason: interface` |
| 停服 | `kill -TERM` | `curl: (7) Failed to connect …`，`exit=7` |
| 坏配置 | `DDOS_QUOTA=abc ./server` | `config error: DDOS_QUOTA must be a positive integer`，`exit=2` |

配置（环境变量，已钉死）：

```bash
DDOS_ADDR=127.0.0.1:18080
DDOS_QUOTA=20          # 接口配额：60 秒窗口内 20 次
DDOS_IP_LIMIT=2        # 单 IP 上限：60 秒窗口内 2 次
DDOS_WINDOW_SEC=60
DDOS_WHITELIST_KEY=drill-2026
```

安全边界：服务只监听 `127.0.0.1`；演练里 `X-Forwarded-For` 由脚本显式写入，等价于可信代理转发。真实部署必须在边缘代理覆盖客户端自带的同名头，否则任何人都能伪造 IP 绕过计数。白名单键只用于事故止血，不能当常态通道。

## 未验证（缺什么条件写清楚）

- 云清洗 / anycast / 运营商牵引：需要云厂商抗 D 产品账号、可切换的 DNS/BGP 入口和真实攻击流量，本环境没有，故不给出数字。
- 真实 SYN Flood 与 `tcp_syncookies` 计数增长：需要在隔离的授权靶场发 SYN 包；本演练只读取了内核开关与 `nstat` 计数口（`TcpExtSyncookiesSent` 等均为 0），不制造对公网目标的流量。
- `somaxconn` 调大后的收益：生产配额测试并发远低于队列上限，未触发排队；只记录当前值 `4096`。

## 浮动说明

生产版的日志时间戳、PID、`Date` 响应头、`nstat` 累计计数、`search_used` 的当前值会随运行时刻变化；正文只引用不随运行漂移的状态码、计数分布、退出码与响应头字段。原理版输出无浮动。
