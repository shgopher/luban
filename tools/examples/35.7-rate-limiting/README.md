# 35.7 限流：可复跑的程序与配置

对应节：[35.7 限流](../../v2/L3-质量属性/35-可用性/35.7-限流.md)

## 跑法

算法部分：

```bash
cd tools/examples/35.7-rate-limiting
go run main.go
```

前置：Go 1.27.1（其它 Go 1.20+ 版本也能跑，输出格式一致）。不需要 Redis、Kafka 或任何外部服务。

生产部分（需要 Docker）：

```bash
docker run --rm --entrypoint nginx -v "$PWD/nginx.conf:/etc/nginx/nginx.conf:ro" nginx:1.27-alpine -t
docker run --rm -d --name nginx-limit -p 18080:8080 -v "$PWD/nginx.conf:/etc/nginx/nginx.conf:ro" nginx:1.27-alpine
for i in $(seq 1 12); do curl --noproxy '*' -s -o /dev/null -w '%{http_code} ' http://127.0.0.1:18080/; done; echo
docker rm -f nginx-limit
```

`verify.sh` 把上面两段连同 dry-run、坏配置、key 选错、按用户 ID 限流、多副本配额和 Go 客户端退避串在一起。Go 客户端在子目录 `retry-after/`，用 `go run retry-after/main.go` 单独跑，跑之前先启动上面那个容器。机器上有 nginx 和 ab 时可直接执行；没有 Docker 时只跑不了生产部分，算法部分照常跑。

## 真实输出

`raw.txt` 是本机一次完整回显：macOS arm64，Go 1.27.1，Docker 29.9.2，镜像 `nginx:1.27-alpine`（Nginx 1.27.5），2026-12-12。

## 哪些数字会漂

- `ab` 的 `Requests per second` 是 loopback 上的压测速率，不是服务容量，换机器会变。
- 12 个连续 curl 里 429 的确切个数会随请求间隔 ±1 漂移：`rate=5r/s`、`burst=5` 意味着每秒漏 5 个，间隔稍长就多放一个。正文写的是实测那一次的值。
- `dry-run` 日志里的 `excess` 与 `client` 取决于请求间隔和 Docker 网桥地址；`limiting requests, dry run` 这段固定。
- 算法部分的数字来自固定的时间戳序列（`trace()`），只要不改输入就不漂。
