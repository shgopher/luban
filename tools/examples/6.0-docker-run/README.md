# 6.0-docker-run：这一节所有命令的可跑环境

[6.0 Docker 上手：镜像、容器与最小命令集](../../../v2/L0-运行时底座/6-容器技术/6.0-Docker上手.md) 的生产版。
一个 70 行的 Go 服务 + 两份 Dockerfile + 一个脚本，把正文引用的每一条回显都跑出来。

## 目录

| 文件 | 是什么 |
|---|---|
| `src/main.go` | 最小 Go 服务：打印 hostname / pid / version，另有 `/hits`（写文件）、`/crash`（自己退出）、`/leak?mb=N`（吃内存）三个端点 |
| `build.sh` | 在宿主机编出 `linux/arm64` 静态二进制到 `bin/server`（省掉拉 ~800 MB 的 golang 镜像，多阶段构建见 6.4） |
| `Dockerfile` | 好顺序：`apk add` 在前、`COPY` 在后 |
| `Dockerfile.bad` | 坏顺序：`COPY` 在前、`apk add` 在后 |
| `run.sh` | 一口气跑完正文引用的全部回显：构建对比、起容器、日志/exec/cp、可写层、卷、网络、五条失败路径、健康检查、推拉镜像 |
| `raw.txt` | `run.sh` 的原始输出（正文里的回显都出自这里） |

## 跑法

需要 Docker（本文实测 29.9.2 / Engine API 1.56）和 Go 1.27。

```bash
cd tools/examples/6.0-docker-run
./build.sh          # 编出 bin/server（5.8 MB，静态链接）
./run.sh            # 约 1 分钟；会创建并清理 demo60-* 容器/卷/网络
```

只想手动敲一遍最小闭环：

```bash
./build.sh
docker build -t demo/svc:1.0 .
docker run -d --name demo60-svc -p 8080:8080 demo/svc:1.0
curl --noproxy '*' http://127.0.0.1:8080/
docker logs demo60-svc
docker rm -f demo60-svc
```

## 真实输出（节选，来自 `raw.txt`）

```text
### 1 编译 + 第一次构建（冷，--no-cache 让每一步都真跑）
第一次构建耗时：7.81s
demo/svc:1.0  25.6MB

0B	ENTRYPOINT ["/app"]
6.1MB	COPY bin/server /app # buildkit
2.89MB	RUN /bin/sh -c apk add --no-cache ca-certifi…
9.49MB	ADD alpine-minirootfs-3.20.10-aarch64.tar.gz…

### 2 改一版，重建：好顺序只有最后一层重建
#6 CACHED
#7 [3/3] COPY bin/server /app
好顺序重建耗时：0.92s

### 3 同样的改动，坏顺序
#7 [3/3] RUN apk add --no-cache ca-certificates tzdata
坏顺序改一版后重建耗时：5.68s

### 4 起容器
{"hostname":"1962580897f8","msg":"hello from container","pid":1,"requests":1,"uptime_s":0,"version":"1.0"}
```

## 会漂的数字

- **构建耗时**：`apk add` 要连 `dl-cdn.alpinelinux.org`，同一台机器实测「坏顺序改一版后重建」出现过
  3.5 / 4.3 / 5.7 / 17.0 / 40.0 / 47.1 秒；好顺序一直是 0.5–0.9 秒。变的那个数正好说明问题：
  坏顺序把「网络 + 装包」放进了每次改代码的路径。
- **容器 ID / hostname**：每次都不一样，正文里的 `1962580897f8` 只是那一次。
- **网段**：默认 bridge 是 `172.17.0.0/16`；这里第 5 个自定义网络拿到 `172.20.0.2`，你的机器上可能是别的。
- **端口 5000**：macOS 的 AirPlay 接收器默认占 5000，所以脚本里的 registry 用 `5001:5000`。
  换 Linux 可以改回 5000。

## 清理

`run.sh` 结尾会删掉 `demo60-*` 容器、`demo60-data` 卷、`demo60-net` 网络，以及
`demo/svc:1.1`、`demo/svc:bad`、`demo/svc:bad2`；**保留 `demo/svc:1.0`** 方便你接着手动敲。

要彻底清干净：

```bash
docker rm -f demo60-svc demo60-reg 2>/dev/null
docker volume rm demo60-data 2>/dev/null
docker network rm demo60-net 2>/dev/null
docker rmi demo/svc:1.0
```
