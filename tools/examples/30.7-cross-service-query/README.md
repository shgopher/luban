# 30.7 跨服务查询与数据聚合：可复跑示例

对应节：[30.7 跨服务查询与数据聚合](../../../v2/L2-架构风格/30-微服务/30.7-跨服务查询与数据聚合.md)。两层演示：原理版（纯 Go 标准库，两个服务各取一页 vs 各取前 `p*size` 条再归并）与生产版（真 Redis 7.4.1 全局投影读模型 + 游标 + 失败路径 + dry-run）。

## 原理版

```bash
cd tools/examples/30.7-cross-service-query && go run ./principle
```

需 Go 1.24+。固定输入 `(r*7)%20<12` 决定 rank 属于服务 A 还是 B，不带随机数；5 页命中率与「修好的代价」跨机器逐字一致。本机 M1 / Go 1.27.1 回显 `raw/principle-local.txt`；远程 Linux 6.8 / Go 1.24.5 回显 `raw/principle-linux.txt`，两文件逐字一致。

## 生产版（远程 Linux 实测）

环境：Ubuntu 24.04.1 / Linux 6.8.0-48-generic / x86_64，Docker 29.10.2，Redis 7.4.1-alpine。为避免覆盖已有数据，只新建独立容器 `luban307-redis`（宿主端口 56385），键统一加前缀 `xq:30.7:`，只写不删。二进制由本机 `GOOS=linux GOARCH=amd64 go build -o /tmp/luban307-prod ./production` 交叉编译后上传为 `/tmp/luban307-20261213/xq`。

先起容器（若尚未起）：

```bash
docker run -d --name luban307-redis -p 56385:6379 redis:7.4.1-alpine
```

复跑（在远程 `/tmp/luban307-20261213/`）：

```bash
./xq -addr 127.0.0.1:56385 -mode seed                         # 覆盖式 ZADD，幂等
./xq -addr 127.0.0.1:56385 -mode query                         # 5 页：读模型 vs naive
./xq -addr 127.0.0.1:56385 -mode cursor -after 10              # 游标取 11..20
./xq -addr 127.0.0.1:56385 -mode stale -prefix xq:30.7:lag3:   # 失败①：投影落后
./xq -addr 127.0.0.1:56385 -mode dry -prefix xq:30.7:lag3:     # 可退：先看待补 1 条
./xq -addr 127.0.0.1:56385 -mode repair -prefix xq:30.7:lag3:  # 补投影
./xq -addr 127.0.0.1:56385 -mode dry -prefix xq:30.7:lag3:     # 待补 0 条
./xq -addr 127.0.0.1:56385 -mode badcursor -after oops         # 失败②：游标非法，rc=2
./xq -addr 127.0.0.1:1 -mode query                             # 失败③：连不上，rc=1
```

真实回显：`raw/production-linux.txt`（seed + 5 页）、`raw/production-failures.txt`（游标、落后、dry-run、修复、两条失败路径）。所有输出不带时间戳，不带随机数，重复跑逐字一致。

浮动说明：原理版与生产版用同一组 200 条 rank、同一归属规则，生产版输出把「正确」列改叫「读模型」，数字一一对应；`seed` 是覆盖式 `ZADD`，重复跑不产生重复数据。生产版的 `stale/repair` 使用独立前缀 `xq:30.7:lag3:`，不影响主 feed 的页结果。

## 安全说明

示例只在新建的 `luban307-redis` 容器内写入 `xq:30.7:*` 键；未删除远程服务器上的任何容器、镜像、文件或数据。用户提供的密码未使用、未落盘（公钥登录可用）。
