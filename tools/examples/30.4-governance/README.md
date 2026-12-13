# 30.4 服务治理：可复跑示例

对应节：[30.4 服务治理](../../../v2/L2-架构风格/30-微服务/30.4-服务治理.md)。两层演示：原理版（纯 Go 标准库，漂移检测 + 重试放大）与生产版（Redis 7.4.1 集中治理配置，真实回显 + 失败路径 + 可退）。

## 原理版

```bash
cd principle && go run main.go        # 需 Go 1.24+
```

固定 8 个服务的配置与基线，逐项比对超时/重试/熔断/并发，再按 `order → payment → user` 把 `(1+retries)` 连乘算重试放大。输出固定：`7 处偏离、4 处高优先级、最坏 18 次下游调用`。本机真实回显见 `raw/principle-local.txt`。

## 生产版（远程 Linux 实测）

环境：Ubuntu 24.04.1 / Linux 6.8.0-48-generic / x86_64 / 1 vCPU / 1968 MB，Docker 29.10.2，Redis 7.4.1-alpine。为避免覆盖已有数据，新建独立容器 `luban304-redis`（宿主端口 56384），键统一加前缀 `gov:30.4:`，只写不删。二进制由本机 `GOOS=linux GOARCH=amd64` 交叉编译后上传。

先起容器（若尚未起）：

```bash
docker run -d --name luban304-redis -p 56384:6379 redis:7.4.1-alpine
```

复跑（在远程 `/tmp/luban304/`，`gov` 为交叉编译二进制；本机可把 `./gov` 换成 `go run .` 并把 `-addr` 指向可达 Redis）：

```bash
./gov -addr 127.0.0.1:56384 -seed                    # 写基线 + 8 个服务配置（幂等）
./gov -addr 127.0.0.1:56384                          # 正常检测：7 处偏离、4 处高
./gov -addr 127.0.0.1:1                              # 失败①：连不上 Redis，退出码 1
./gov -addr 127.0.0.1:56384 -case=missing            # 失败②：配置缺失，用基线兜底并告警
./gov -addr 127.0.0.1:56384 -case=bad                # 失败③：熔断阈值 200% 被判高危
./gov -addr 127.0.0.1:1 -local-fallback              # 可退：Redis 不可用走本地兜底，退出码 0
./gov -addr 127.0.0.1:56384 -prefix=gov:nope:        # 基线未写入，退出码 2
```

真实回显：`raw/production-linux.txt`（seed + 两次检测，逐字一致）、`raw/production-failures.txt`（三条失败路径 + 可退 + 基线缺失）。

浮动说明：本演示的检测结果完全由 Redis 里的配置值决定，不带时间戳、不带随机数，跨机器逐字一致；`seed` 是幂等写（HSET 覆盖同名 field），重复跑不产生额外偏离。原理版与生产版用同一组 8 个服务配置，但生产版按服务名排序输出，行序不同、条目一一对应。

## 安全说明

示例只在新建的 `luban304-redis` 容器内写入 `gov:30.4:*` 键；未删除远程服务器上的任何容器、镜像、文件或数据。`-case=missing` / `-case=bad` 只在程序内存里临时改值，不写回 Redis。
