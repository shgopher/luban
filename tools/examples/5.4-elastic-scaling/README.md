# 5.4 弹性伸缩与自动扩缩容 · 可复现证据

对应节：[5.4 弹性伸缩与自动扩缩容](../../../v2/L0-运行时底座/5-云计算基础/5.4-弹性伸缩与自动扩缩容.md)

## 跑法

前置：Go 1.21+（原理版）；Docker（生产版）。

```bash
# 原理版：三笔账，纯标准库，无依赖
cd tools/examples/5.4-elastic-scaling/principle
go run main.go

# 生产版探针：静态编译后挂进容器
cd tools/examples/5.4-elastic-scaling/prod
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o probe-linux main.go

# 实验1：CPU 配额怎么写成 cgroup 数字
docker run --rm --cpus=0.1 alpine:3.20 cat /sys/fs/cgroup/cpu.max   # 10000 100000

# 实验2：同样 500 万次运算在不同配额下的耗时
docker run --rm --cpus=0.1 -e MODE=quota -e BUSY=5000000 \
  -v "$PWD/probe-linux:/probe:ro" alpine:3.20 /probe

# 实验3：优雅下线——docker stop 发 SIGTERM，进程做完在途任务再退
CID=$(docker run -d -e MODE=grace -e GRACE_SEC=3 \
  -v "$PWD/probe-linux:/probe:ro" alpine:3.20 /probe)
docker logs "$CID"; docker stop "$CID"; docker logs "$CID"; docker rm -f "$CID"

# 实验4：副本够了但配额没给够——4 个 --cpus=0.1 容器 vs 1 个 --cpus=1
for i in 1 2 3 4; do
  docker run --rm --cpus=0.1 -e MODE=quota -e BUSY=3000000 \
    -v "$PWD/probe-linux:/probe:ro" alpine:3.20 /probe
done
docker run --rm --cpus=1 -e MODE=quota -e BUSY=3000000 \
  -v "$PWD/probe-linux:/probe:ro" alpine:3.20 /probe
```

## 这个例子算什么 / 验什么

- **原理版（principle/main.go）**：三笔可复算的账——① 一次反应式扩容的 5 段延迟合计；② 需求容量 vs 地域配额的缺口；③ 三种计费组合的月成本。全部固定输入、纯标准库，任何环境逐字一致。单价是示例值，按自己云厂商替换。
- **生产版（prod/main.go）**：两个探针——`quota` 做固定浮点运算并打印耗时，`grace` 收到 SIGTERM 后在途任务做完再退。用来实测"配额怎么卡住算力"和"优雅下线窗口够不够"。

## 真实输出（raw/）

| 文件 | 环境 | 关键结论 |
|---|---|---|
| `local-go1.27.txt` | 本机 Go 1.27.1 / darwin | 三笔账：101 秒 / 缺口 5 台 / $76.80→$50.40→$32.40 |
| `remote-go1.24.txt` | 远程 Ubuntu 24.04.1 / Go 1.24.5 | 与上逐字一致 |
| `remote-docker-quota.txt` | 远程 Docker 29.10.2 / alpine:3.20 | `--cpus=0.1→10000 100000`、`0.5→50000 100000`；`--cpus=2` 报"只有 1 CPUs" |
| `remote-docker-quota2.txt` | 同上 | 远程宿主 load 60+，0.1 核 500 万次耗时 20.5ms（受负载干扰，仅作存在性证据） |
| `local-docker-quota.txt` | 本地 Docker 29.9.2 | 500 万次：0.1 核 199ms / 0.5 核 8.5ms / 2 核 8.8ms |
| `remote-docker-grace.txt` | 远程 Docker | SIGTERM → 等在途 3 秒 → exit=0，stop 等待 11 秒 |
| `local-docker-grace-kill.txt` | 本地 Docker | stop --time=1 < 在途 3 秒 → SIGKILL exit=137，日志停在"等在途请求完成" |
| `local-docker-quota-sim.txt` | 本地 Docker 29.9.2 / 8 核 | 4 个 `--cpus=0.1` 副本各 91–108ms vs 1 个 `--cpus=1` 副本 5ms，约 18–21 倍 |

## 浮动说明

- 压测耗时随机器负载浮动：远程宿主 load 60+、1 核，数字只作"配额确实限制算力"的存在性证据；倍率对比看本地干净环境那份。
- 单价、阶段耗时都是示例/公共量级，不是任何厂商的报价或承诺。
- 优雅下线的 `stop_wait` 含 `docker stop` 自身开销，比在途任务时间多 1–8 秒属正常。

## 远程资源

只在远程新建 `/root/luban54-20261216/` 与自建静态二进制、临时容器（全部 `--rm` 或已删除）；未删远程任何既有内容。
