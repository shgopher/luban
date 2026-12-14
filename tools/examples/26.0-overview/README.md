# 26 章概论：分层与依赖的两笔账

对应正文：[第 26 章 分层与依赖 · 概论](../../../../v2/L2-架构风格/26-分层与依赖/0-概论.md)。

## 跑法

前置：本机 Go 1.24+（无数据库、无第三方包、无网络请求）。

```bash
cd tools/examples/26.0-overview
go run ./principle     # 两笔账的手算对齐 + 业务文件 sha256
bash run.sh            # 全部：手算 → go list 依赖方向 → 两个组装点 → 直连对照 → go vet
go vet ./...
```

远程复跑（只新建目录，不删除任何既有对象）：把本目录拷到服务器的 `/root/luban260-overview-20261213/`，在副本里执行 `bash run.sh`。本轮本机 Go 1.27.1 darwin/arm64、远程 Linux 6.8 / Go 1.24.5，输出逐字一致。

## 输入与手算

两笔账都是**教学模型**，用来证明「结构决定改动落点」，不是性能基准。

**账一，换存储实现要改几个文件**：`infra/db1` 与 `infra/db2` 是两个签名相同的存储实现。

- 直连写法：`direct/service/service.go` 直接 `import infra/db1`，`direct/cmd/main.go` 也构造 `db1`；换成 `db2` 要改 **2 个文件**。
- 倒置写法：`usecase.Repo` 接口定义在业务侧，两个实现都满足它；`cmd/db1/main.go` 与 `cmd/db2/main.go` 是两个组装点，换实现只选另一个命令，改 **1 个文件**，业务文件 **0 个**。

**账二，加一条折扣规则动几处**：输入来自 26.1 的典型场景（金卡 85 折、银卡 92 折、其余原价）。

- 按技术角色切：`controller/order.go`、`service/order.go`、`dao/order.go`、`view/order.go`，**4 处**。
- 按变化原因切：只有 `domain/order.go` 的 `Price`，**1 处**。

金卡订单 `o-1` 金额 `10000` 分，`10000 × 85 / 100 = 8500` 分；两个组装点与直连版都打印 8500。

## 真实回显

`raw/local.txt` 与 `raw/remote.txt` 各 23 行，`diff -u` 无差异。关键几行：

```text
账一 换实现：直连改 2 个文件 [direct/service/service.go direct/cmd/main.go]
账一 换实现：倒置改 1 个文件 [cmd/db2/main.go]，业务文件 0 个
账二 加折扣规则：按技术角色动 4 处 [controller/order.go service/order.go dao/order.go view/order.go]
账二 加折扣规则：按变化原因动 1 处 [domain/order.go]
luban260/usecase -> context luban260/domain
luban260/infra/db2 -> context fmt luban260/domain luban260/usecase
luban260/direct/service -> context luban260/domain luban260/infra/db1
存到 db1：o-1 应付 8500 分
存到 db2：o-1 应付 8500 分
```

`go list` 那三行是依赖方向的机器证据：`usecase` 只认识 `domain`，两个 `infra` 实现反过来认识 `usecase` 的接口，只有直连版 `direct/service` 认识具体 `db1`。

## 浮动说明

- 文件数与处数来自上面写死的输入清单，换项目要换成自己的清单再数；它不是行业统计。
- `sha256` 是本目录两个业务文件的真实摘要；改过这两个文件，摘要会变，正文里的值要同步重跑更新。
- `infra/db1`、`infra/db2` 用内存 `map` 代替真实数据库，只为把依赖方向跑出来；生产级 MySQL + GORM + 真 HTTP 的回显在 26.2–26.5 的示例区，不在本目录。
