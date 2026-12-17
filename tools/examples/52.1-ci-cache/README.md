# 52.1 构建与缓存：可复跑示例

对应正文：[52.1 构建与缓存](../../../v2/L5-工程效能/52-持续集成/52.1-构建与缓存.md)

本目录保存两层演示：

- `principle/main.go`：原理版，算关键路径、缓存命中率与边际节省。Go 1.24.5 / 1.27.1 均跑过。
- `production/`：生产版，用 Docker BuildKit + Buildx 把依赖缓存和编译缓存导出/导入本地目录，含 Dockerfile、构建脚本与钉死 digest 的基础镜像。
- `raw.txt`：远程 Ubuntu 24.04.1 + Docker 29.10.2 + Buildx 0.39.1 + BuildKit 0.35.2 的真实回显；本机 go1.27.1 的原理版输出逐字一致。

## 原理版

```sh
cd principle
GO111MODULE=off go run main.go
```

输出见 `raw.txt`。四组关键路径是 19.5 / 6.5 / 7.2 / 6.6 分钟，边际节省是 3.5 / 2.1 / 0.7 / 0.6 分钟。

## 生产版

前置：Docker Engine ≥ 24（验证用 29.10.2），`docker buildx` 可用（验证用 0.39.1）。

```sh
cd production
# 第一次：没有缓存，导出到 cache-a
CACHE_DST=../cache-a sh build.sh

# 第二次：从 cache-a 导入，命中后导出到 cache-b
CACHE_SRC=../cache-a CACHE_DST=../cache-b TAG=luban521-app:warm sh build.sh

# 看产物输出（UUID 每次不同）
docker run --rm luban521-app:warm

# 失败路径一：源码变化，依赖仍 CACHED，编译重跑
# （在另一份上下文里改 main.go 后）
CACHE_SRC=../cache-b CACHE_DST=../cache-c TAG=luban521-app:srcchange sh build.sh

# 失败路径二：缓存不可用，构建仍成功
NO_CACHE=1 TAG=luban521-app:nocache2 sh build.sh
```

`build.sh` 只把 `CACHE_SRC` / `CACHE_DST` / `NO_CACHE` / `TAG` 翻译成 `docker buildx build` 参数，没有隐藏步骤。

## 浮动说明

- 构建耗时随机器负载、第一次拉取基础镜像与模块代理速度变化；`raw.txt` 的 `DONE 190.0s`、`DONE 2.0s`、`DONE 35.0s`、`DONE 135.6s` 是 2026-12-16 远程机器实测，不是承诺值。
- 产物打印的 UUID 每次不同，只需确认以 `build ok` 开头、退出码为 0。
- 基础镜像用 digest 钉死；若仓库同步的 tag 指向新 digest，重新取 `docker inspect --format '{{index .RepoDigests 0}}' golang:1.24.5-alpine` 并更新 `Dockerfile`。
- 远程验证只新建专用目录与容器/镜像，未删除既有内容。
