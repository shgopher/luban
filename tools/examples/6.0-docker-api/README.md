# 6.0-docker-api：不用 docker 命令，直接对 daemon 说 HTTP

[6.0 Docker 上手：镜像、容器与最小命令集](../../../v2/L0-运行时底座/6-容器技术/6.0-Docker上手.md) 的**原理版**。
一百三十行、只用标准库：把 HTTP 的 TCP 拨号换成 unix socket 拨号，然后按顺序发
`create` → `start` → `logs` → `inspect` → `changes` → `delete` 六个请求，把「一条 `docker run` 到底是什么」摊开。

## 跑法

需要本机 Docker daemon 可用，且已经有 `alpine:3.20`（没有会自动拉的话先手动拉一次：

```bash
docker pull alpine:3.20
```

```bash
cd tools/examples/6.0-docker-api
go run .
```

程序自己找 socket：`DOCKER_HOST` 如果是 `unix://...` 就用它，否则先试 Docker Desktop 的
`~/.docker/run/docker.sock`，再退回 Linux 的 `/var/run/docker.sock`。也可以手动指：

```bash
go run . -sock /var/run/docker.sock
```

程序会真的起一个容器、真的删掉它；不会碰你已有的镜像和数据。

## 真实输出（来自 `raw.txt`，连跑 4 次的第 1 次）

```text
== ① 先敲一下门：daemon 在不在 ==
GET  /v1.56/_ping                      → 200 "OK"  (17.659ms)

== ② 一条 docker run 在 API 上就是这 4 个请求 ==
POST /v1.56/containers/create         → 201  id=c8c6bae4e6b5  (92.505ms)
POST /v1.56/containers/{id}/start     → 204（204 = 成功且没有响应体）  (154.851ms)
GET  /v1.56/containers/{id}/logs      → 200  (5.021ms)
     stdout 帧："这是 stdout\nc8c6bae4e6b5"
     stderr 帧："这是 stderr"

== ③ 容器停止后还剩什么 ==
State: status=exited exitcode=0 oom=false
可写层 改：/tmp
可写层 增：/tmp/hello.txt
```

## 会漂的数字

四次连续运行，`create` 92.5 / 26.3 / 34.1 / 30.5 ms，`start` 154.9 / 79.5 / 123.6 / 87.9 ms，
`logs` 4–5 ms。**能站住的是量级和比例**：`start` 一直比 `create` 贵（建 namespace + exec 进程），
`logs` 一直在毫秒级；具体毫秒受 Docker Desktop 那层 Linux 虚拟机、宿主负载影响。

容器 ID 与 `stdout` 帧里的那 12 位每次都不一样——容器里的 hostname 默认就是容器 ID 的前 12 位。

## 顺带量的一条：命令行自己的开销

正文用它说明「CLI 不快、快的是 daemon」。同机三次：

```bash
for i in 1 2 3; do /usr/bin/time -p docker run --rm --entrypoint true demo/svc:1.0 2>&1 | grep real; done
# real 0.36 / real 0.18 / real 0.18
```

对比本程序量到的 `create + start`（约 0.12 + 0.09 秒），差额就是 `docker` 客户端自己的活：
启动进程、解析参数、连 socket、把日志接回来、最后删容器。需要先有 `demo/svc:1.0`（见 `6.0-docker-run`）。
