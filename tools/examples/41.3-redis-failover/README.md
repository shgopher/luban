# 41.3-redis-failover：主从切换到底断多久

[41.3 缓存穿透 / 击穿 / 雪崩](../../../v2/L4-组件与技术/41-缓存/41.3-缓存穿透-击穿-雪崩.md) 的配套代码，补的是「雪崩的第二种形态：缓存整层不可用」里最常见的一幕——**主从切换**。

用 Docker 起 1 主 + 2 从 + 3 哨兵，灌 1000 个 key，两个客户端同时以 500 QPS 读，然后 `docker kill` 掉主库，量出「从主库挂掉到读请求重新拿到缓存」到底隔了多久。

## 拓扑

| 容器 | 角色 | 宿主机端口（仅方便手工看） |
|---|---|---|
| `f413-master` | 主库 | 6501 |
| `f413-replica1` / `f413-replica2` | 从库 | 6502 / 6503 |
| `f413-sentinel1..3` | 哨兵，quorum 2 | 26379 / 26380 / 26381 |
| `f413-app` | 压测程序（宿主机 build 好静态二进制，扔进 alpine 跑） | — |

压测程序跑在同一个 docker 网络里，所以哨兵返回的主库地址（容器 IP:6379）能直接连上；宿主机端口只是映射出来方便 `redis-cli` 手工观察，程序不走宿主机端口。

## 两个客户端

- **A：写死主库地址** `redis.NewClient({Addr: "master:6379"})` —— 不知道有从库，也不知道有哨兵。
- **B：走哨兵** `redis.NewFailoverClient({MasterName: "mymaster", SentinelAddrs: [...]})` —— 连的是哨兵，订阅 `+switch-master`，主库换了自动跟过去。

两个客户端都是 `DialTimeout/ReadTimeout/WriteTimeout = 200ms`、`MaxRetries = 1`、`PoolSize = 8`，每次 `GET` 外面再套 400ms 的 context 超时。

## 跑法

需要 Docker（带 compose v2）和 Go 1.27。镜像用 `redis:7.4-alpine` 与 `alpine:3.20`。

```bash
cd tools/examples/41.3-redis-failover

# 哨兵默认参数：down-after-milliseconds 30000，failover-timeout 180000
./run.sh

# 调优参数：主库 5 秒没回应就判死
./run.sh 5000 10000

# 四个参数：down-after、failover-timeout、压测时长（秒）、就绪后多久 kill（秒）
./run.sh 5000 10000 60 8
```

`run.sh` 做这些事：`up.sh` 起环境并等哨兵认全拓扑 → `go build` 出 linux/arm64 静态二进制 → 起 `f413-app` → 等它写完 `ready` → 睡几秒后 `docker kill f413-master`，把 kill 时刻写进 `killed_at` → 等程序跑完 → 收集程序输出和哨兵事件时间线，合并成 `raw.txt`。

拆环境：`./down.sh`。

## 输出节选

哨兵默认参数（`./run.sh 30000 180000 75 8`）：

```text
相对 kill 的时刻 | 事件
+30.15s | +sdown master mymaster 172.18.0.2 6379
+30.20s | +odown master mymaster 172.18.0.2 6379 #quorum 3/2
+30.81s | +switch-master mymaster 172.18.0.2 6379 172.18.0.3 6379

── 客户端 B（走哨兵 mymaster）
   不可用窗口：t=10.24s（kill）→ t=41.53s（最后一个失败），共 31.30s；t=41.54s 起恢复成功
   窗口内失败 14532 次（按 30000 QPS 折算，生产上这段时间回源 938858 次）
   折算：全放行 → 938858 次回源；限流 500 QPS → 15648 次落到库，剩下 923210 次被拒

── 客户端 A（写死主库地址 master:6379）
   不可用窗口：t=10.24s → 实验结束（t=76.95s），共 66.71s，一直没恢复
   错误分布：3884× dial tcp: lookup master on 127.0.0.11:53: no such host；
             60× dial tcp 172.18.0.2:6379: connect: connection refused

=== 数据完整性（切换后，用客户端 B 读） ===
DBSIZE=1000，1000 个 key 里读到 1000 个、丢 0 个
```

调优参数（`./run.sh 5000 10000 60 8`）：

```text
+5.18s | +sdown master mymaster 172.18.0.2 6379
+5.24s | +odown master mymaster 172.18.0.2 6379 #quorum 3/2
+6.42s | +switch-master mymaster 172.18.0.2 6379 172.18.0.3 6379

── 客户端 B（走哨兵 mymaster）
   不可用窗口：t=10.21s（kill）→ t=17.41s（最后一个失败），共 7.19s
   折算：全放行 → 215736 次回源；限流 500 QPS → 3596 次落到库，剩下 212140 次被拒
```

## 三个结论

1. **窗口几乎全花在「等它死透」上**。默认参数下判定 30.15s、选主 0.66s、客户端重连 0.49s，合计 31.30s。`down-after-milliseconds` 调到 5000，窗口降到 7.19s，回源折算从 93.9 万次降到 21.6 万次——只改一个配置项。
2. **写死地址的客户端不会自己恢复**。A 到实验结束都失败，而且错误从 `connection refused` 变成 `lookup master: no such host`（容器没了，Docker DNS 解析不出名字）。生产上写 IP 的表现是一直连不上，直到有人改配置重启。
3. **这次没丢数据，但不代表不会丢**。`DBSIZE=1000`、丢 0 个，是因为主库被 kill 前 1.5 秒就写完并复制过去了。Redis 主从复制是异步的，主库突然挂掉时「刚写进主库、还没传到从库」的 key 会随主库一起消失。

## 文件

| 文件 | 说明 |
|---|---|
| `docker-compose.yml` | 1 主 + 2 从 + 3 哨兵 + 压测容器 |
| `sentinel.conf.tpl` | 哨兵配置模板，`up.sh` 替换占位符后生成三份 |
| `up.sh` / `down.sh` | 起 / 拆环境 |
| `run.sh` | 一键跑完一次实测，产出 `raw.txt` |
| `main.go` | 压测程序：预置数据、两个客户端并发读、统计窗口与错误分布 |
| `raw-down30s.txt` / `raw-down5s.txt` | 两组参数的完整原始输出 |
| `raw.txt` | 上面两份的合并版 |

## 注意

- `app`（二进制）、`conf/`（哨兵配置）、`ready`、`killed_at` 都是运行产物，仓库里不保留，`run.sh` 每次重新生成。
- 哨兵会往自己的配置文件里写 runid 和 config-epoch，所以三个哨兵必须各用一份配置，不能共用一个文件。
- `up.sh` 的 `docker compose down` 必须带 `--profile app`，否则 profile 里的压测容器清不掉，下次 `up` 会撞上已删除的网络。
- 端口 6501–6503 / 26379–26381 是宿主机映射，只为手工观察；改了端口不影响程序（程序在 docker 网络内走容器名）。
