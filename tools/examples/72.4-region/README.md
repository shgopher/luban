# 72.4-region：多地域部署的代码、配置与测量数据

[72.4 多地域部署与就近接入](../../../v2/L4-组件与技术/72-国际化与多地域/72.4-多地域部署与就近接入.md) 的配套示例区。两层演示都在这里：原理版是四十来行 Go，生产版是 nginx 配置 + 三个区域后端，都能在一台 Ubuntu 上复跑。

## 目录

| 路径 | 是什么 | 怎么跑 |
|---|---|---|
| `code/principle/main.go` | 原理版：一张「地址 → 区域」的表 + 最长前缀匹配 | `cd code/principle && go run main.go` |
| `code/backends/main.go` | 三个区域的假后端，用来验证入口选路与 fail-open | `go build -o backends .`，再 `./backends 28281 cn-north` |
| `nginx.conf` | 生产版：`geo` + `map` 做地域路由，`upstream` 带 `backup` 兜底 | 后端 28281/28282/28283，入口 28290；需 `--network host` |
| `nginx-rollback.conf` | 可退版：两条区域线路指回 `zone_global`，等价于"关掉地域路由" | 覆盖 `nginx.conf` 后 `nginx -t && nginx -s reload` |
| `verify.sh` | 一键复现：原理版 → 起后端 → 起 nginx → 七条路由 → 两条失败路径 → 可退 → 复原 | `bash verify.sh` |

## 数据

| 文件 | 来源 | 地点 / 日期 |
|---|---|---|
| `raw/a-dns-probe.txt` | `dig` 对不同解析器的解析结果 | 洛阳，2026-11-21 |
| `raw/b-ecs-matrix.txt` | EDNS Client Subnet 矩阵（7 个子网 → 6 城） | 洛阳，2026-11-21 |
| `raw/c-rtt-probe.txt` / `raw/d-public-rtt.txt` | 各地到源的 RTT、公网建连梯度 | 洛阳，2026-11-21 |
| `raw/e-ttl-jitter.txt` | TTL 抖动采样 | 洛阳，2026-11-21 |
| `raw/f-nginx-geo.txt` | `geo` 分流结果 | 洛阳，2026-11-21 |
| `raw/g-ipgeo.txt` | IP 库比对 | 洛阳，2026-11-21 |
| `raw/h-fra-resolver.txt` | 三种解析器的建连对照（3 ms vs 324 ms） | 法兰克福，2026-12-18 |
| `raw/i-fra-ecs.txt` | ECS 矩阵的第二视角 | 法兰克福，2026-12-18 |
| `raw/j-fra-ttl.txt` | TTL 采样（与洛阳对照） | 法兰克福，2026-12-18 |
| `raw/k-principle.txt` | 原理版的真实输出 | 法兰克福远程机，2026-12-18 |
| `raw/l-nginx-prod.txt` | 生产版七条路由 + 两条失败路径 + 可退回显 | 法兰克福远程机，2026-12-18 |

正文里的每个数字都能对到上面某一份 `raw/*.txt`；没有指针的采样不会写进正文。

## 跑之前先看这三条

1. **端口会撞车**。`verify.sh` 用 28281–28283 与 28290。机器上若已有别的 nginx 或后端占着这些端口，改 `nginx.conf` 与脚本里的端口号，别直接覆盖。
2. **`--network host` 是必须的**。入口要按 `$remote_addr` 判地域，容器网络会把它改成网桥地址；测试用 `X-Forwarded-For` 头模拟客户端，生产要换成真实四层负载均衡的网段，`set_real_ip_from 0.0.0.0/0` 不能照抄。
3. **`backup` 不是冗余**。`zone_global` 只有一个成员时，它挂了就是全员 502（见 `raw/l-nginx-prod.txt` 的失败路径二）。要么给它两个成员，要么承认这是单点。

清理：`verify.sh` 的 `trap` 会收掉自己起的容器与进程；手工跑过的话，`docker rm -f <容器名>` 再 `pkill -f backends` 即可，别动机器上别人的容器。