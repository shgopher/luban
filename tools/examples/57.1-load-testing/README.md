# 57.1 压测方法论：闭环/开环模拟与 k6 实测

对应书稿：[57.1 压测方法论](../../v2/L5-工程效能/57-容量与成本治理/57.1-压测方法论.md)。

## 目录

- `principle/sim.go` —— 原理版：40 行核心逻辑（共 42 行，含两行空行），用 4 个服务位、50 毫秒处理时间、50 毫秒排队上限的离散模型，对比闭环 4/8 用户与开环 80/160 请求/秒。
- `production/target.go` —— 被压的 Go HTTP 服务：`GET /work`，默认 100 毫秒处理时间、4 个服务位、最长排队 300 毫秒，超时返回 503。
- `production/closed.js` —— 场景 A：闭环 `constant-vus`（8 个虚拟用户，6 秒），错误率阈值 5%，`abortOnFail: true`。
- `production/open.js` —— 场景 B：开环 `constant-arrival-rate`（80 请求/秒，6 秒，预分配 40 VU，最多 160 VU），阈值记录失败率但不中止。
- `production/starve.js` —— 失败路径一：开环但 `preAllocatedVUs: 2`、`maxVUs: 2`，每秒 80 请求发不出去，产生大量 `dropped_iterations`。
- `production/stopline.js` —— 失败路径二：开环 80 请求/秒、10 秒，失败率阈值 `rate<0.05` 且 `abortOnFail: true`，触线自动中止。
- `production/run.sh` —— 一键复现脚本：编译 target、启动容器、依次跑四个 k6 场景并执行 `k6 inspect`。
- `raw/` —— 本轮真实回显：
  - `principle.txt`：Go 1.27.1 运行 `sim.go` 的输出（含 `gofmt -l` 无输出确认）。
  - `production-env.txt`、`production-env-target.txt`：远程环境与 target 启动日志。
  - `production-closed.txt`、`production-open.txt`、`production-starve.txt`、`production-stopline.txt`：四个场景的 k6 原始输出。
  - `production-inspect.txt`：`k6 inspect closed.js` 的 dry-run 输出。

## 实测环境

优先使用远程 Ubuntu 服务器 Docker，验证结束后已清理本轮创建的容器、网络和 `/root/luban571` 目录：

- 宿主：Ubuntu 24.04.1 LTS（Linux `6.8.0-48-generic` x86_64），1 核 CPU，1968 MB 内存，Docker 29.10.2
- 原理版容器：`golang:1.27.1-bookworm`（Go 1.27.1 linux/amd64）
- 生产版构建：`golang:1.27.1-bookworm`（`CGO_ENABLED=0 go build`，`gofmt -l target.go` 无输出）
- 被压服务运行镜像：`debian:12-slim`
- 压测工具：`grafana/k6:0.57.0`（k6 v0.57.0，commit `50afd82c18`，linux/amd64）

生产版使用另一组参数（100ms / 4 个服务位 / 排队 300ms），且远程是 1 核共享虚拟机，其他任务也占用 CPU，绝对毫秒会偏高；正文只对比形状，不把绝对 P99 和原理版逐格对齐。

## 原理版：怎么跑

```bash
# 把本目录放到远程 /root/luban571 后执行
docker run --rm -v /root/luban571:/w -w /w/principle \
  golang:1.27.1-bookworm sh -c 'gofmt -l .; wc -l sim.go; go run sim.go'
```

本轮真实输出见 `raw/principle.txt`：

```text
go version go1.27.1 linux/amd64
---
42 sim.go
闭环4用户      完成 36  失败  0  P99  50ms
闭环8用户      完成 36  失败  0  P99 100ms
开环80/s     完成 36  失败  0  P99  50ms
开环160/s    完成 36  失败 28  P99 100ms
```

## 生产版：怎么跑

```bash
# 在远程 Ubuntu 上，把本目录放到 /root/luban571 后执行
/root/luban571/production/run.sh /root/luban571
```

`run.sh` 做的事等价于：

```bash
docker network create luban571-net

docker run --rm -v /root/luban571:/w -v /root/luban571/gocache:/root/.cache/go-build \
  -w /w/production golang:1.27.1-bookworm \
  sh -c 'gofmt -l target.go; CGO_ENABLED=0 go build -o target target.go'

docker run -d --name luban571-target --network luban571-net \
  -v /root/luban571/production:/app:ro debian:12-slim \
  /app/target -latency 100ms -slots 4 -max-wait 300ms

for f in closed open starve stopline; do
  docker run --rm --network luban571-net \
    -v /root/luban571/production:/scripts:ro -w /scripts \
    grafana/k6:0.57.0 run --no-color --quiet "$f.js"
  echo "$f exit=$?"
done

docker run --rm --network luban571-net \
  -v /root/luban571/production:/scripts:ro -w /scripts \
  grafana/k6:0.57.0 inspect closed.js
```

本轮 `run.sh` 退出码汇总：`closed exit=0`、`open exit=99`、`starve exit=0`、`stopline exit=99`、`inspect exit=0`。

关键结果：

| 场景 | 关键输出 | 结论 |
|---|---|---|
| A 闭环 8 VU | `http_req_failed 0.00%`、`http_reqs 35.50/s`、`p(99)=291.26ms`、exit 0 | 0 失败，吞吐受“用户数 ÷ 延迟”限制 |
| B 开环 80 请求/秒 | `http_req_failed 52.71%`、`p(99)=686.37ms`、`dropped_iterations=14`、exit 99 | 超过服务能力 40 请求/秒，约一半失败 |
| 失败路径一：VU 不够 | `Insufficient VUs`、`dropped_iterations=199`、`http_reqs 13.79/s`、`0.00%` 失败、exit 0 | 无效压测：实际发压远低于目标速率 |
| 失败路径二：停手线 | `http_req_failed 57.99%`、10 秒配置实际只发 100 个请求、`stopping test prematurely`、exit 99 | `abortOnFail` 触线自动中止 |

## 清理

本轮验证结束后已在远程执行并确认无残留：

```bash
docker rm -f luban571-target
docker network rm luban571-net
rm -rf /root/luban571
```