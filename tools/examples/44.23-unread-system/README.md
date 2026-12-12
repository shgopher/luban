# 44.23 未读数系统 · 示例区

对应正文：[44.23 未读数系统](../../../v2/L4-组件与技术/44-数据库/44.23-未读数系统.md)

本目录给两种演示：

- **原理版**（`code/principle.go`）：不依赖任何组件，`go run` 即可，把三种未读方案的计算走一遍。
- **生产版**（`code/production.go`）：连真实 Redis + 真实 MySQL，展示偏移量和严格去重表两条路径。

## 环境（远程实测，2026-12-13）

- Ubuntu 24.04.1 LTS / x86_64 / Go 1.24.5 / Docker 29.10.2
- Redis：`redis:7.4-alpine` → **7.4.12**，容器 `luban4423-redis`，`--maxmemory 8mb --maxmemory-policy allkeys-lru --appendonly no`
- MySQL：**8.0.46**，容器 `luban4423-mysql`
- 依赖：go-sql-driver/mysql v1.9.3；Redis 用标准库手写 RESP，无第三方依赖
- 按项目铁律，实验结束**未删除**远程任何容器 / 镜像 / 库表。

## 跑法

原理版（本机 Go 即可）：

```bash
cd code
go run principle.go
```

预期（实测）输出：

```text
方案一 偏移量：u1001=6, u1002(新)=0, 进页面后=0
方案二 红点：u1001=true, u1002=false
方案三 快照差：未读=7, C发布+1后=8
[快照被LRU淘汰/重启丢失] 降级未读=0
对比:若错误地'快照当0'参与求和 → 33
```

生产版：先按正文起的 Redis / MySQL 容器，把 `production.go` 里的 `redisAddr` / `mysqlDSN` 换成你的地址，然后：

```bash
go mod init u4423
go mod edit -require=github.com/go-sql-driver/mysql@v1.9.3
GOFLAGS=-mod=mod go run production.go
```

实测输出（见 `raw/remote-2026-12-13.txt` 实验6）：

```text
[偏移量] Redis HGET + 差值 → u1001 未读 = 6
[严格去重] MySQL COUNT(is_read=0) → u1001 未读 = 2
[失败路径] 重复键 INSERT → err = Error 1062 ... Duplicate entry '1001-5001'
```

## raw 目录

- `raw/remote-2026-12-13.txt`：远程全部真实回显（版本、偏移量、红点、快照差、LRU 淘汰、MySQL 去重表与 1062、生产版 Go 运行）。
- `raw/principle-go-local.txt`：原理版本机 `go run` 回显。

## 浮动说明

- LRU 淘汰的 `evicted_keys` 具体数值随灌入的 key 数量与时序浮动，本文固定用「50 个 250KB 灌入 → 淘汰 25 个、快照被清」这一组实测值。
- 时间戳用固定整数（1765612800 等），不取当前时间，保证比对结果稳定。
- 「若错误地快照当0求和得 33」是代码算出的真实值，用来说明降级逻辑不能省。
