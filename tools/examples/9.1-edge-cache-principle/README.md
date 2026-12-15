# 9.1 边缘缓存原理 —— 示例区

对应正文：`v2/L0-运行时底座/9-CDN与边缘/9.1-边缘缓存原理.md`

## 这里有几样东西

| 文件 | 是什么 | 在哪跑 |
|---|---|---|
| `principle/main.go` | **原理版**：纯 Go，手算 4 对象小例子 + Zipf 容量表 + 键乘法效应 + 节点稀释表，无第三方依赖 | 任何有 Go 的机器 |
| `prod/nginx.conf` | **生产版配置**：nginx 1.27-alpine，容器内同时跑源站（8081）与边缘缓存（80），三组 `location` 对照键设计 | Docker 容器 |
| `prod/run.sh` | **生产版验证**：6 个 utm 参数对照、id 入键、private 失败路径、配置回滚演练 | 同一台机器 |
| `raw/principle-local-go1.27.1.txt` | 原理版本机输出（Go 1.27.1 / darwin arm64） | — |
| `raw/principle-remote-go1.24.5.txt` | 原理版远程输出（Go 1.24.5 / linux amd64），去空行后与本机逐字一致 | — |
| `raw/prod-remote-ubuntu24.04.1.txt` | 生产版全部五步真实回显（Ubuntu 24.04.1 / Docker 29.10.2 / nginx 1.27-alpine） | — |

## 跑法

### 原理版（1 分钟）

```bash
cd tools/examples/9.1-edge-cache-principle/principle
GO111MODULE=off go run main.go
```

`GO111MODULE=off` 是为了在书稿仓库（非 Go module）里直接跑单文件；在有 `go.mod` 的目录里去掉它也能跑。

### 生产版（5 分钟，需要 Docker）

```bash
# 建容器（只创建，不碰已有容器）
docker run -d --name luban91-edge -p 19091:80 nginx:1.27-alpine

# 把配置复制进容器（不在宿主机挂卷，回滚演练时改的是容器内副本）
docker cp prod/nginx.conf luban91-edge:/etc/nginx/nginx.conf
docker exec luban91-edge nginx -t
docker restart luban91-edge          # 让新配置生效；reload 会因 pid 路径不同失败

# 跑验证
bash prod/run.sh
```

预期：`raw` 六次全 `MISS`；`norm` 六次只有第一次 `MISS`；`id=7` 第二次 `HIT`、换 `id=8` 重新 `MISS`；`private` 两次全 `MISS`；回滚演练两次 `MISS`、切回后两次 `HIT`。真实回显见 `raw/prod-remote-ubuntu24.04.1.txt`。

### 回退 / 清理

正文给的回退口径是「把缓存键配置换回上一个版本再 reload」，演练已经写在 `run.sh` 第 5 步。要彻底停掉本示例，命令是 `docker stop luban91-edge`，确认后自己执行 `docker rm luban91-edge`；本示例区**没有**在任何机器上执行过删除，容器留在原处供复核。

## 哪些数字会漂

- 原理版是纯计算，**所有数字都是确定值**，双端逐字一致；换 α 或 N 才会变。
- `100000/81 = 1234.57`，程序按四舍五入打印 `1235 QPS`；写成「约 1200」是量级口径，两种都对，正文用精确值。
- 生产版的 `X-Cache-Status` 是确定值（前 4 步），只要不手工清缓存、不改 TTL；改了 `proxy_cache_valid` 或 `inactive` 后要重新 `docker restart`。
- `nginx -s reload` 在容器里报 `invalid PID number ""`，因为配置把 pid 写在 `/tmp/nginx.pid` 而容器最初用默认配置启动；用 `docker restart` 规避，这是真实踩到的坑，不是「预期输出」。

## 实测环境

- 原理版：本机 Go 1.27.1 darwin/arm64；远程 Go 1.24.5 linux/amd64（Ubuntu 24.04.1 LTS）。
- 生产版：Ubuntu 24.04.1 LTS（x86_64，欧洲机房）、Docker 29.10.2、`nginx:1.27-alpine`。
- 远程服务器上原有的 `luban118-nginx`、`luban118-redis` 容器与其它实验产物均未改动；本示例只创建了 `/root/luban91-nginx/` 目录与 `luban91-edge` 容器。
