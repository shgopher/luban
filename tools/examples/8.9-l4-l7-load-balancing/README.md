# 8.9 四层与七层负载均衡示例

对应节：[8.9 负载均衡：四层转发、七层转发](../../../v2/L0-运行时底座/8-网络/8.9-四层与七层负载均衡.md)。

两层演示分开跑：

- `principle/`：不依赖任何中间件，用 Go 模拟“按连接分发”在扩容后为什么慢。
- `production/`：在 Ubuntu 24.04.1 LTS 上用 Docker 29.10.2 跑 nginx:1.27.5-alpine，验证 L4 不看路径、L7 按路径分发、后端故障与配置回退。

两层不是同一组输入：原理版的数字是模拟出来的连接数；生产版的回显来自真实 HTTP 请求。正文已分别标注。

## 原理版

环境：Go 1.27.1，darwin/arm64。随机数种子固定为 7。

```bash
cd principle
go run .
```

关键回显：

```text
new backend share: 10 old x 100 conns + 2 new backends
round_robin churn= 2%/min  t= 5: 1.7% t=10: 2.8% t=30: 8.2% t=60:10.5% | should=16.7%, half_at=32min
least_conn churn= 2%/min  t= 5:11.1% t=10:16.4% t=30:16.6% t=60:16.6% | should=16.7%, half_at=4min
round_robin churn= 5%/min  t= 5: 4.1% t=10: 6.5% t=30:13.2% t=60:16.0% | should=16.7%, half_at=14min
least_conn churn= 5%/min  t= 5:16.6% t=10:16.6% t=30:16.6% t=60:16.6% | should=16.7%, half_at=2min
round_robin churn=20%/min  t= 5:10.7% t=10:14.1% t=30:17.6% t=60:16.3% | should=16.7%, half_at=4min
least_conn churn=20%/min  t= 5:16.6% t=10:16.6% t=30:16.6% t=60:16.6% | should=16.7%, half_at=1min
```

改 `rand.NewSource(7)` 的种子，分钟数会漂；这是模拟，不是生产压测。完整输出在 `raw/principle.txt`。

## 生产版

环境：Ubuntu 24.04.1 LTS，内核 6.8.0-48-generic，1 vCPU / 1.9 GiB，Docker 29.10.2，镜像 `nginx:1.27.5-alpine`。端口 41080（L4）、41081（L7）必须空闲。

```bash
# 在装好 Docker 的 Linux 主机上
cd production
bash setup.sh
bash verify.sh
```

`setup.sh` 遇到同名容器会跳过，不会删除已有容器；`verify.sh` 只会停止/启动它自己创建的 `lb89-backend-a`。

关键回显：

```text
=== L4: four requests carrying the same path ===
backend=A remote_addr=192.168.128.4
backend=B remote_addr=192.168.128.4
backend=A remote_addr=192.168.128.4
backend=B remote_addr=192.168.128.4

=== L7: one keep-alive connection, two different paths ===
backend=A remote_addr=192.168.128.4
backend=B remote_addr=192.168.128.4
```

`curl -v` 里出现 `Re-using existing connection`，说明两条不同路径共用了一条客户端连接，但被七层送到了不同后端。

故障路径里停掉 A 后，第一条 `/api` 请求的 Nginx 日志出现 `upstream timed out` 和 `upstream server temporarily disabled`，客户端仍拿到 200，因为 `backup` 后端接住了请求：

```text
2026/12/14 15:48:22 [error] ... upstream timed out (110: Operation timed out) ... upstream: "http://192.168.128.2:80/api/ping"
2026/12/14 15:48:22 [warn]  ... upstream server temporarily disabled while connecting to upstream
```

回退演练是在宿主机恢复 `nginx-front.conf` 后执行 `docker exec lb89-front nginx -s reload`，回显 `reload ok`。因为配置是 bind mount 且容器里只读，不能直接在容器内 `cp` 覆盖 `/etc/nginx/nginx.conf`。

完整回显在 `raw/production.txt`，配置全文在 `production/nginx-front.conf`、`nginx-backend-a.conf`、`nginx-backend-b.conf`，一键脚本在 `production/setup.sh` 与 `production/verify.sh`。

## 会漂的部分

- `remote_addr=192.168.128.4` 是 Docker 网桥地址，换主机可能变成别的网段。
- `curl -v` 的日期、连接句柄地址每次都不同。
- `max_fails=1 fail_timeout=5s` 窗口内，A 恢复后短期仍可能走 B；等 5 秒后会重新参与轮询。
