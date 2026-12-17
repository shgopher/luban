# 55.1 发布策略 · 可复跑示例

对应节：[55.1 发布策略](../../../v2/L5-工程效能/55-发布与回滚/55.1-发布策略.md)。

## 环境

- 远程：Ubuntu 24.04.1 LTS，Docker 29.10.2，Go 1.24.5，1 核约 1.9 GiB。
- 镜像：`nginx:1.27-alpine`（容器里 `nginx -v` 报 `nginx/1.27.5`，拉取到的 image digest 为 `sha256:65645c7b…`）。
- 远程端口：`18081`（验证前确认端口空闲；本次 18080 已被其它任务占用）。
- 远程工作目录：`/root/luban551-20261217/`；容器统一前缀 `luban551-`，网络 `luban551-net`。

## 原理版：稳定分桶 + 金丝雀 + 滚动替换

纯 Go 标准库，不依赖任何中间件。

```bash
cd /root/luban551-20261217/principle
go build -o checker main.go
./checker
```

本机也能跑：`cd tools/examples/55.1-release-strategies/principle && go run main.go`。

真实回显：`raw/01-remote-principle-20261217.txt`；本机 Go 1.27.1 交叉验证在 `raw/06-local-principle-20261217.txt`，去掉远程 SSH 的 CRLF 后逐行一致。
关键数字：8 个用户的 FNV-1a 桶号依次为 2、6、13、14、21、25、27、79；放量到 10% 时桶号 <10 的 quinn、mia 看到 v2（2/8）；25% 时再加 ken、victor、ivan（5/8）；滚动 8 副本、maxSurge=1、maxUnavailable=0 时，每一步总副本数在 8 与 9 之间摆动，旧副本从 8 递减到 0。

## 生产版：Nginx 做蓝绿 / 金丝雀 / AB

### 起环境

```bash
mkdir -p /root/luban551-20261217/prod
# 把 blue.conf / green.conf / bad.conf / down.conf / blue.html / green.html 上传到该目录
cd /root/luban551-20261217/prod
cp blue.conf nginx.conf
docker network create luban551-net 2>/dev/null || true
docker run -d --rm --name luban551-blue  --network luban551-net \
  -v "$PWD/blue.html:/usr/share/nginx/html/index.html:ro" nginx:1.27-alpine
docker run -d --rm --name luban551-green --network luban551-net \
  -v "$PWD/green.html:/usr/share/nginx/html/index.html:ro" nginx:1.27-alpine
docker run -d --rm --name luban551-router --network luban551-net -p 18081:80 \
  -v "$PWD/nginx.conf:/etc/nginx/nginx.conf:ro" nginx:1.27-alpine
docker exec luban551-router nginx -t
curl -s http://127.0.0.1:18081/
```

### 蓝绿切换与回滚

```bash
cp green.conf nginx.conf && docker exec luban551-router nginx -s reload
curl -s http://127.0.0.1:18081/          # green v2
cp blue.conf  nginx.conf && docker exec luban551-router nginx -s reload
curl -s http://127.0.0.1:18081/          # blue v1
```

### 金丝雀（按 X-User 稳定分组，10%）

```bash
curl -s -H 'X-User: user1'  http://127.0.0.1:18081/canary   # green v2
curl -s -H 'X-User: user2'  http://127.0.0.1:18081/canary   # blue v1
curl -s -H 'X-User: user1'  http://127.0.0.1:18081/canary   # green v2（重复仍同组）
```

### AB 测试（50% 分组）

```bash
curl -s -H 'X-User: user1' http://127.0.0.1:18081/ab   # green v2
curl -s -H 'X-User: user3' http://127.0.0.1:18081/ab   # blue v1
```

### 两条失败路径与回退

```bash
# 路径 1：upstream 缺分号，配置测试失败，reload 前就被挡住
cp bad.conf nginx.conf
docker exec luban551-router nginx -t     # rc=1，unexpected "}" ... :5

# 路径 2：upstream 指向没有服务的 127.0.0.1:9999，请求 502
cp down.conf nginx.conf && docker exec luban551-router nginx -s reload
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:18081/   # 502

# 回退
cp blue.conf nginx.conf
docker exec luban551-router nginx -t
docker exec luban551-router nginx -s reload
curl -s http://127.0.0.1:18081/          # blue v1
```

真实回显：`raw/02-remote-nginx-setup-20261217.txt`、`raw/03-remote-strategies-20261217.txt`、`raw/04-remote-canary-ab-20261217.txt`。

滚动策略的生产清单在 `rolling.yaml`（8 副本、`maxSurge: 1`、`maxUnavailable: 0`）。远程 Docker 的 `registry.k8s.io/kubectl:v1.28.2` 在**没有 kubeconfig / 没有集群**时连 `apply --dry-run=client` 都会报 `localhost:8080 connection refused`、rc=1，见 `raw/05-remote-kubectl-no-cluster.txt`。所以 `kubectl apply` 这一层标「未验证 + 缺一个可连接的 Kubernetes 集群（≥2C4G）」；逐批状态由原理版的真实输出与清单字段共同给出，不冒充已在集群跑过。

## 浮动说明

- 原理版用 FNV-1a（`hash/fnv`），生产版 Nginx `split_clients` 用 MD5；两者**不是同一个哈希**，所以同一个 userID 会落到不同版本。正文只对齐机制（稳定分桶 + 比例放量），不对齐具体用户归属。
- `split_clients` 的比例是概率，不是精确配额。本次扫 60 个 `user1`…`user60`，10% 档命中 6 个；换一批 ID 或改比例，名单会变。
- 日期、容器 ID、镜像 digest 随重跑变化；版本行 `nginx version: nginx/1.27.5` 与状态码 200/502 才是判据。

## 收尾

只停止本示例自己创建的容器，不碰服务器上其它任务：

```bash
docker stop luban551-router luban551-green luban551-blue
```

`--rm` 会在停止后移除这三个容器；未删除远程既有镜像、网络或文件。
