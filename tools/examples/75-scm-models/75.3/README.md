# 75.3 仓储 WMS：示例说明

对应正文：[75.3 仓储 WMS：入库、库位、波次、拣选、盘点](../../../../v2/L4-组件与技术/75-供应链与物流架构/75.3-仓储WMS.md)

## 目录

- `main.go`：原理版，71 行 Go（只用标准库），用 100 个 SKU、500 张订单、6 个库区对比「随机库位/ABC 库位」×「单订单拣选/8 单波次」四种组合的行走距离、拣选行数、秒/单与单/人时。固定随机种子 2026，结果可复现。
- `prod/`：生产版，PostgreSQL 16 + Go（`github.com/lib/pq` v1.10.9）。建表与种子数据在 `prod/schema.sql`，程序实现按 ABC 分区与温区推荐库位、两段失败路径（无行锁超卖、无幂等重扣）、行锁 + 唯一键幂等 + 动碰盘点同事务、20 并发抢 5 件、补偿回滚、`DRY_RUN=1` 和数据库不可用时 fail-closed。

## 跑法

原理版（本机有 Go 1.27+，或使用文中钉死摘要的 Docker 镜像）：

```bash
cd tools/examples/75-scm-models
go run ./75.3
# 或
docker run --rm -v "$PWD/75.3":/src -w /src \
  golang@sha256:8d48e12ec56735e9358640898b9d9b9fcca110612ed8a5567438c0a1baa24e66 \
  go run main.go
```

生产版（需要 Docker；容器名与网络名都带本节前缀，跑完手动清理）：

```bash
docker network create luban753-net
docker run -d --rm --name luban753-pg --network luban753-net \
  -e POSTGRES_PASSWORD=luban753 -e POSTGRES_DB=wms \
  -p 127.0.0.1:55432:5432 postgres:16-alpine
docker exec luban753-pg postgres --version

cd tools/examples/75-scm-models/75.3/prod
docker run --rm --network luban753-net -v "$PWD":/src -w /src \
  golang@sha256:8d48e12ec56735e9358640898b9d9b9fcca110612ed8a5567438c0a1baa24e66 \
  sh -c "go run ."

# dry-run：只判定不扣减
docker run --rm --network luban753-net -v "$PWD":/src -w /src -e DRY_RUN=1 \
  golang@sha256:8d48e12ec56735e9358640898b9d9b9fcca110612ed8a5567438c0a1baa24e66 \
  sh -c "go run ."

# fail-closed：数据库不可达时退出码 1
docker run --rm --network luban753-net -v "$PWD":/src -w /src \
  -e DATABASE_URL='postgres://postgres:luban753@127.0.0.1:1/wms?sslmode=disable&connect_timeout=3' \
  golang@sha256:8d48e12ec56735e9358640898b9d9b9fcca110612ed8a5567438c0a1baa24e66 \
  sh -c "go run ."
```

说明：容器内没有外网时，可把本机 Go 模块缓存挂进去并离线运行：`-v "$HOME/go/pkg/mod":/go/pkg/mod -e GOFLAGS=-mod=mod -e GOPROXY=off`。仓库只提交 `prod/go.mod` 与 `prod/go.sum`，不提交 `vendor/`。

跑完清理：

```bash
docker rm -f luban753-pg
docker network rm luban753-net
```

## 真实输出

完整原始回显见上一层 [raw-75.3.txt](../raw-75.3.txt)。原理版：

```text
① 随机库位 + 单订单拣选           行走 168.8 m/单  行数 2.0  秒/单 176.3  单/人时  20.4  行走占比 80%
② ABC 库位 + 单订单拣选         行走 125.7 m/单  行数 2.0  秒/单 140.4  单/人时  25.6  行走占比 75%
③ ABC 库位 + 8 单波次         行走  31.0 m/单  行数 1.5  秒/单  41.4  单/人时  87.0  行走占比 62%
④ 随机库位 + 8 单波次           行走  32.3 m/单  行数 1.5  秒/单  42.5  单/人时  84.8  行走占比 63%
```

生产版摘要（PostgreSQL 16.16、Go 1.27.1）：

```text
=== 失败路径 1：先查后扣、没有行锁（并发拣选同一库位）===
10 个拣选员都读到 1 件、都通过检查：放行 10 笔，库存 -9 件

=== 失败路径 2：网络重试重发同一拣选任务（没有幂等）===
任务 pick-001 第一次：库存 5 → 4
任务 pick-001 第二次（超时重试）：库存 4 → 3（同一任务被扣了两次）

=== 生产做法：行锁 + 唯一键幂等 + 动碰盘点同事务 ===
20 个并发拣选（每个 1 件，共 5 件库存）：成功 5 笔，不足 15 笔，库存 0 件，动碰盘点任务 5 条
```

## 验证记录（2026-12-18）

- 远程 Ubuntu 服务器 `189.24.91.75`：当时机器被其他任务占满（load average 25–32、可用内存约 400 MB），`go run` 被系统终止/超时，未能完成。按任务方允许的回退方案改用本地 Docker，验证后清理所有带 `luban753-` 前缀的容器和网络。
- 本地 Docker（macOS arm64）原理版：`golang@sha256:8d48e12e…`（go1.27.1 linux/arm64）跑通 `main.go`，输出与正文、raw-75.3.txt 一致。
- 本地 Docker 生产版：`postgres@sha256:32d89e53…`（PostgreSQL 16.16）配合同一 golang 镜像跑通正常路径、`DRY_RUN=1` 与 fail-closed（退出码 1），原始回显存于 `raw-75.3.txt`。linux/amd64 的 postgres 镜像摘要为 `sha256:74da1b01…`，与 arm64 不同但同为 16.16。
- 数据均为程序内生成的合成示例（100 个 SKU、500 张订单、12 个库位），不涉及真实仓库。