# 18.5-failover：故障检测与切换

[18.5-故障检测与切换](../../../v2/L1-分布式原理/18-数据复制/18.5-故障检测与切换.md) 的配套代码：原理版是两次可复跑的心跳仿真，生产版是 Redis 7.4.1 + Sentinel 的一主一从三哨兵真实切换。

## 原理版：开篇误判数字

```bash
GO111MODULE=off go run rt.go    # RTT 均值 50ms，2 万次采样，种子 20261031
go run .                        # H/T/J 模型，每组 2000 万次采样，种子 20261122
```

输出节选（`raw-rt.txt` / `raw.txt`，本机 Go 1.27.1 与远程 Go 1.24.5 逐字一致）：

```text
超时 100ms：2743/20000 = 13.71%
超时 250ms：132/20000 = 0.66%

超时 T(ms)    T/H     每次心跳误判率      每小时误报      检测延迟 p50    检测延迟 p99
700           1.40    6.76e-02            486.4           450ms           695ms
1000          2.00    3.38e-03            24.3            750ms           995ms
2000          4.00    1.50e-07            0.00108         1750ms          1995ms
```

## 生产版：Redis Sentinel 切换

```bash
bash prod/run.sh
```

前置：Docker 与 `redis-cli`，镜像 `redis:7.4.1`。脚本只创建 `luban185e-net` 与 `luban185e-*` 容器，不执行 `docker rm` / `network rm`；重复运行会复位主从关系与哨兵状态。客户端命令从仍存活的容器内部按地址发出，macOS Docker Desktop 与 Linux 都能跑。

真实回显：`prod/raw-prod.txt`（本机 Docker 29.9.2）与 `prod/raw-prod-remote.txt`（远程 Docker 29.10.2）。除 Docker 版本与 Redis build 号外逐字一致，包含：客户端写错备库得到 `READONLY`、旧主停机 `No route to host`、哨兵把主地址从 .2 切到 .3、旧主重启后被降级且写入被拒、`SENTINEL failover` 回切成功。

⚠️ 脚本使用固定网段 `172.37.18.0/24`；若与已有 Docker 网络重叠，需先换一个未占用的 `/24` 再重跑。远程实验只新建容器、网络与 `/tmp/luban185-verify/` 目录，未删除任何已有内容。
