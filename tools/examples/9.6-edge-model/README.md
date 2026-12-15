# 9.6-edge-model：边缘计算模型的原理版与生产版

对应正文：[9.6 边缘计算模型](../../../v2/L0-运行时底座/9-CDN与边缘/9.6-边缘计算模型.md)

## 这里有几样东西

| 文件 | 是什么 | 在哪跑 |
|---|---|---|
| `principle-min.go` | **原理版**：纯 Go，20–40 行，算平均延迟 / 月成本 / 临界响应大小，正文代码块就是它 | 任何有 Go 的机器 |
| `main.go` | 原理版的完整展开：另外打印回源带宽、临界值表、前置拦截阈值 | 任何有 Go 的机器 |
| `prod/nginx.conf` | **生产版配置**：nginx 1.27.5 + njs 0.8.10，同一容器里 8081 当中心源站、80 当边缘节点 | Docker 容器 |
| `prod/edge.js` | 边缘函数：验签 → 灰度 → 回源，三段判定 | nginx njs 运行时 |
| `prod/sign.go` | Go 写的 HMAC-SHA256 签名器，算法与密钥和 edge.js 一致 | 任何有 Go 的机器 |
| `prod/verify.sh` | 生产版验证：四种请求路径 + 两条失败路径 + 回滚演练 | 有 docker 与 curl 的机器 |
| `prod/edge-broken.js` | 故意缺 `export default` 的坏规则，用来演示 `nginx -t` 把它挡在门外 | 失败路径 B |
| `raw-principle-min-local.txt` | 原理版本机输出（Go 1.27.1 / darwin arm64） | — |
| `raw-principle-min-remote.txt` | 原理版远程输出（Go 1.24.5 / Ubuntu 24.04.1 / linux amd64），与本机逐字一致 | — |
| `raw-prod-remote.txt` | 生产版全部七步真实回显（Ubuntu 24.04.1 / Docker 29.10.2 / nginx 1.27.5 / njs 0.8.10） | — |

## 跑法

### 原理版（30 秒）

```bash
cd tools/examples/9.6-edge-model
GO111MODULE=off go run principle-min.go
```

`GO111MODULE=off` 是为了在书稿仓库（非 Go module）里直接跑单文件；在有 `go.mod` 的目录里去掉它也能跑。完整展开版是 `go run .`（需要 go.mod）。

真实输出见 `raw-principle-min-local.txt` / `raw-principle-min-remote.txt`，两端逐字一致：

```text
本地完成 | 平均延迟ms | p99ms | 20KB月成本万元 | 200KB月成本万元
0% | 75.0 | 75 | 5.70 | 33.70
50% | 46.7 | 79 | 6.97 | 20.96
80% | 27.3 | 79 | 7.72 | 13.32
100% | 14.4 | 14 | 8.23 | 8.23
临界响应 = (边缘费-中心费)/单位回源成本 = 36250 B ≈ 35.4 KiB
20KB 前置拦截需挡掉 144.3%
200KB 前置拦截需挡掉 24.4%
```

### 生产版（5 分钟，需要 Docker）

```bash
# 建容器（只创建，不碰已有容器）
docker run -d --name luban96-edge -p 19096:80 nginx:1.27.5-alpine

# 复制配置，先测后推
docker cp prod/nginx.conf luban96-edge:/etc/nginx/nginx.conf
docker cp prod/edge.js    luban96-edge:/etc/nginx/conf.d/edge.js
docker exec luban96-edge nginx -t
docker restart luban96-edge

# 验签：算法与密钥和 edge.js 一致
go run prod/sign.go u124   # => 679e8f52...bf365

# 四条请求路径
curl -sS --noproxy '*' http://127.0.0.1:19096/health
curl -sS --noproxy '*' 'http://127.0.0.1:19096/buy?uid=u123'                    # 401
curl -sS --noproxy '*' -H 'X-Token: 679e8f52...' 'http://127.0.0.1:19096/buy?uid=u124'  # 边缘灰度
curl -sS --noproxy '*' -H 'X-Token: 2805417a...' 'http://127.0.0.1:19096/buy?uid=u125'  # 回源
```

`docker exec ... nginx -s reload` 在这个容器里会报 `invalid PID number ""`，因为配置把 pid 写在 `/tmp/nginx.pid` 而容器最初用默认配置启动；用 `docker restart` 规避。这是真实踩到的坑，不是预期输出。

### 回退 / 清理

正文给的回退口径是「`nginx -t` 失败就不要 restart；规则灰度后错误率上升就把上一版 `edge.js` 复制回去」。`prod/verify.sh` 第 6、7 步完整演练了坏规则被挡住与切回后的恢复。要彻底停掉本示例，执行 `docker stop luban96-edge`，确认后自己执行 `docker rm luban96-edge`；本示例区**没有**在任何机器上执行过删除，容器留在原处供复核。

## 哪些数字会漂

- 原理版是纯计算，所有数字都是确定值，双端逐字一致；换单价或 QPS 才会变。
- 临界值 35.4 KiB 由示例单价算出，不是物理常数；把人力摊进去会抬到约 56 KiB（正文已写推导）。
- 生产版的 `EDGE-GRAY` / `CENTER-OK` 是确定值，只要不改 `edge.js` 的灰度判据（末位偶数）和签名密钥。
- 云厂商边缘函数的控制台部署标「未验证 + 缺账号与域名条件」，本示例区没有冒充跑过。

## 实测环境

- 原理版：本机 Go 1.27.1 darwin/arm64；远程 Go 1.24.5 linux/amd64（Ubuntu 24.04.1 LTS）。
- 生产版：Ubuntu 24.04.1 LTS（x86_64）、Docker 29.10.2、`nginx:1.27.5-alpine`、njs 0.8.10。
- 远程服务器上原有的容器与其它实验产物均未改动；本示例只创建了 `/root/luban96-verify/` 目录与 `luban96-edge` 容器。只在容器内删除过自己临时写入的 `nginx.bad.conf` 与 `edge-broken.js` 测试副本，未删除任何容器、镜像、目录或既有实验产物。
