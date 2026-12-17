# 55.6 灰度与流量染色 · 可运行示例

对应节：[55.6 灰度与流量染色](../../v2/L5-工程效能/55-发布与回滚/55.6-灰度与流量染色.md)

正文里的 Go 片段和 Envoy 配置都是摘录；这里给完整程序、配置与远程真实回显。

## 目录

- `main.go`：原理版，纯标准库 Go 仿真（10 跳链路、入口清洗、独立随机切）
- `prod/main.go`：生产版业务服务（读 `x-canary`、按 `FORWARD` 决定是否透传）
- `prod/envoy.yaml`：Envoy 1.33.0 配置（edge 覆盖写、eastwest 按染色路由、unsafe 不清洗对照）
- `prod/envoy-rollback.yaml`：回退配置（edge 只保留 baseline 路由）
- `raw/01-remote-docker-go.txt`：原理版远程 Docker 原始输出
- `raw/02-remote-docker-envoy.txt`：生产版远程 Docker 原始输出

## 原理版跑法

```bash
# 本机（Go 1.24+）
go run main.go

# 远程 Ubuntu 24.04 + Docker 29.10.2
docker run --rm -v "$PWD:/src" -w /src golang:1.24-alpine \
  sh -c 'go build -o /tmp/canary main.go && /tmp/canary'
```

固定 `seed=1`、`n=10000`，一次跑出四个场景：① 10 跳链路固定丢/99.9%/99% 的 all-canary 与 mixed 占比；② 一条混部路径；③ 客户端伪造染色头的清洗对比；④ 3 个服务独立 50% 随机切的版本组合（25.3%/74.7%，理论 25%/75%）。远程 `golang:1.24-alpine`（go1.24.13）输出见 `raw/01-remote-docker-go.txt`，与正文逐字一致。

## 生产版跑法（Envoy 1.33.0）

远程 Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic）+ Docker 29.10.2 上实测，步骤：

```bash
docker network create luban556-net
docker run --rm -v "$PWD/prod:/src" -v "$PWD/bin:/out" -w /src -e CGO_ENABLED=0 \
  golang:1.24-alpine sh -c 'go build -o /out/app main.go'

run_svc() {  # name service version downstream forward
  docker run -d --name "$1" --network luban556-net --restart=no \
    -v "$PWD/bin/app:/app/app:ro" \
    -e SERVICE="$2" -e VERSION="$3" -e DOWNSTREAM="$4" -e FORWARD="$5" \
    alpine:3.20 /app/app
}
run_svc luban556-order-v1       order     v1 http://luban556-envoy:10081 true
run_svc luban556-order-v2       order     v2 http://luban556-envoy:10081 true
run_svc luban556-order-broken   order     v2 http://luban556-envoy:10081 false
run_svc luban556-inventory-v1   inventory v1 "" true
run_svc luban556-inventory-v2   inventory v2 "" true

docker run -d --name luban556-envoy --network luban556-net --restart=no \
  -p 127.0.0.1:18086:10080 -p 127.0.0.1:18087:10081 -p 127.0.0.1:18088:10082 \
  -v "$PWD/prod/envoy.yaml:/etc/envoy/envoy.yaml:ro" envoyproxy/envoy:v1.33.0
```

验证的五条请求、两条失败路径与回退命令见正文「生产版」一节；完整原始回显见 `raw/02-remote-docker-envoy.txt`。关键结果：

- baseline / canary 双链正常：`order v1 + inventory v1` 与 `order v2 + inventory v2`
- 伪造 `x-canary` 在 18086 被覆盖为 `baseline`，在 18088（不清洗）落到 canary
- `order-broken` 忘了透传：order v2、inventory v1（混部）
- 停 `inventory-v2`：order 返回 `http=502`，body 带下游 `503`；停 `order-v2`：入口返回 `503`
- 用 `envoy-rollback.yaml` 重启 Envoy 后，带 `x-beta: 1` 也回 baseline

## 浮动说明

- 原理版输出与 Go 版本、机器无关（固定 seed）；场景 C 的 90.6% 与理论 90.4% 差 0.2 个百分点是 10000 次抽样的随机波动。
- 生产版回显中的错误串来自 Envoy 自身，版本钉在 `envoyproxy/envoy:v1.33.0`；换 Envoy 版本时先跑 `envoy --mode validate -c envoy.yaml`。
- 远程验证只创建了 `luban556-*` 容器、`luban556-net` 网络和 `/root/luban556` 目录，验证后已清理，未触碰服务器上其他并行任务的内容。