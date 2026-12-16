# 1.1 功能性需求与非功能性需求 · 可复现实测

对应正文：[1.1 功能性需求、非功能性需求、约束](../../../v2/需求/1-需求工程/1.1-功能性需求与非功能性需求.md)。

## 原理版：一条 NFR 的四件套与 P99 手算

前置：本机 Go 1.27.1（darwin/arm64）或任意 Go 1.24+；无第三方依赖。

```bash
cd principle
go vet ./...
go run .
```

真实回显（`raw/principle-local.txt`，sha1 `9a5971d090d003cf35535135c2599d45b6a0e98e`）：

```text
FR: FR-001 | 超过 30 分钟未支付 → 订单已取消并释放库存
NFR 可验收=true | http_server_request_duration_seconds | p99<=200ms @ 100 并发
CONSTRAINT: 订单数据不出境 | negotiable=false
n=10 平均=48.1ms P99(rank=10)=400ms 判定=false
```

远程 Docker 同跑（Go `1.24.5-alpine`）：

```bash
ssh root@<host> 'cd /root/luban11-20261216 && docker run --rm -v "$PWD/principle:/src:ro" -w /src golang:1.24.5-alpine sh -c "go vet ./... && go run ."'
```

`raw/principle-remote.txt` 与本机逐字一致，sha1 同为 `9a5971d0…`。这组输入固定，不漂。

## 生产版：Docker + k6 验同一条判据

前置：Linux 主机（实测 Ubuntu 24.04 / x86_64）、Docker 29.10.2；镜像 `golang:1.24.5-alpine`、`alpine:3.20`、`grafana/k6:0.57.0`。脚本只新建自建目录、镜像、网络与容器，不删除远程既有对象；容器名 `luban11-server-20261216`，网络 `luban11-net-20261216`。

```bash
scp -r principle prod root@<host>:/root/luban11-20261216/
ssh root@<host> 'mkdir -p /root/luban11-20261216/raw && cd /root/luban11-20261216 && bash prod/run-remote.sh'
scp root@<host>:/root/luban11-20261216/raw/remote-20261216.txt raw/
```

四个场景判据（完整回显 `raw/remote-20261216.txt`，最终文件 sha1 `deb3b06a38664a8c44079b2e569cabccd4e24386`）：

| 场景 | 命令要点 | 真实结果 | 说明 |
|---|---|---|---|
| A 低负载 | `VUS=1 DURATION=5s P99_LIMIT_MS=200` | `p(99)=63.18ms`，`EXIT=0` | 通过，但 1 并发证明不了 100 并发目标 |
| B 目标负载 | `VUS=100 DURATION=10s P99_LIMIT_MS=200` | `p(99)=514.03ms`，`EXIT=99` | 阈值未达标，真实失败路径 |
| C 拍脑袋放宽 | `P99_LIMIT_MS=400` | `p(99)=489.28ms`，`EXIT=99` | 放宽到 400ms 仍失败，数字不能随手改 |
| D 可退 | `P99_LIMIT_MS=800` | `p(99)=367.35ms`，`EXIT=0` | 临时放宽阈值并留评审记录，仅演示可退命令 |

关键几行原文：

```text
===== A 低负载 1 VU：阈值通过，但不足以证明 100 并发目标 =====
   ✓ http_req_duration..............: avg=10.85ms p(95)=59.25ms p(99)=63.18ms  max=94.4ms
EXIT=0

===== B 目标负载 100 VU，阈值 200ms：真实失败路径 =====
   ✗ http_req_duration..............: avg=331.72ms p(95)=428.57ms p(99)=514.03ms max=636.4ms
time="2026-12-16T10:50:45Z" level=error msg="thresholds on metrics 'http_req_duration' have been crossed"
EXIT=99

===== D 可退：同样 100 VU，把阈值放宽到 800ms（仅演示命令，实际需评审留痕） =====
   ✓ http_req_duration..............: avg=310.21ms p(95)=360.21ms p(99)=368.63ms max=404.86ms
EXIT=0
```

## 浮动说明

- 原理版是固定切片，任何机器都一样；`rank=10` 是按 `10×0.99=9.9` 向上取整得到。
- k6 的毫秒数会随宿主机负载漂移。判据看的是 **A 通过、B 失败、C 失败、D 通过** 这组关系，以及 `EXIT` 值；每次具体 p99 不保证逐字相同。
- `SLOW_ABOVE=20`、`SLOW_MS=300` 是服务端人为制造的拐点：并发超过 20 时每次多睡 300ms，用来让“负载前提”这个抽象字段有可观察的后果。它不是业务系统的性能结论。
- 远程只创建 `/root/luban11-20261216/`、网络 `luban11-net-20261216`、镜像 `luban11-server:20261216` 与自建容器；未删除任何远程既有内容，也未使用或保存口令。
