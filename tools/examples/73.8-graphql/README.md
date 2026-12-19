# 73.8 GraphQL：按需取字段的聚合层 —— 示例区

「订单详情页」这一个业务，用两层演示把 GraphQL 讲透：**原理版**手写执行器看 N+1 怎么长出来，
**生产版**用真实的 gqlgen v0.17.98 服务 + 四道护栏 + 可退开关，全部数字来自本机实测。

## 目录

| 文件 | 是什么 | 怎么跑 |
|---|---|---|
| [toy/](toy/) | 原理版：手写「按字段解析」执行器，数下游调用次数，演示 N+1 与 DataLoader 批量合并 | `cd toy && go run .` |
| [schema.graphqls](schema.graphqls) | 生产版的聚合 schema（Query / Order / User / friends 自引用） | — |
| [server.go](server.go) | 生产版：gqlgen 服务 + 深度/成本/introspection/persisted query 四道护栏 + `-fallback` 可退 + REST 对照端点 | `go build -o gql738 .` |
| [experiment.sh](experiment.sh) | 实验矩阵（A–H）：N+1 计数、护栏逐一实测、可退、REST 对照、gqlgen 默认行为 | `go build -o gql738 . && bash experiment.sh` |
| [raw.txt](raw.txt) | 上面矩阵的真实输出 | — |
| graph/ | gqlgen 生成的代码（generated.go / models_gen.go / schema.resolvers.go）+ 手写 resolver | — |

## 版本

本机实测：macOS / Apple M1 / Go 1.27.1。

| 依赖 | 版本 | 用途 |
|---|---|---|
| `github.com/99designs/gqlgen` | v0.17.98 | 生产版服务（schema → 代码生成 → 执行器） |
| `github.com/vektah/gqlparser/v2` | v2.5.64 | 深度 / 成本 / introspection 三道护栏共用查询解析 |
| GraphQL 标量 | gqlgen 内置 | toy 不用任何库，纯标准库 |

## 运行生产版

前置：Go 1.27.1（`go.mod` 声明 `go 1.27`），首次运行需联网下载依赖；`curl` 用于请求。

```bash
go mod download
go run . -preload=false -latency 3     # 裸 resolver；-preload=true 切批量合并
# 另一个终端：
curl -s -X POST -H 'content-type: application/json' \
  -d '{"query":"{ orders(first: 20) { id user { name } } }"}' \
  http://127.0.0.1:18090/graphql
```

完整实验矩阵：`go build -o gql738 . && bash experiment.sh`（脚本默认用同目录下的 `gql738`，也可用 `BIN=...` 指定）。

## 生成命令（改 schema.graphqls 才需要重跑）

```bash
# gqlgen 需要先在 go.mod 里（go get github.com/99designs/gqlgen），且模块里至少有一个 .go 文件
GOFLAGS=-mod=mod go run github.com/99designs/gqlgen --config gqlgen.yml generate
```

踩坑记录（都真实撞过）：

1. **`validator.LoadSchema` 不带内建标量**——`ID`/`Int`/`String` 会报 `Undefined type ID`。
   要用顶层的 `gqlparser.LoadSchema`（它内部先拼上 `validator.Prelude`）。
2. **`validator.Validate` 返回的是 `gqlerror.List`**（不是 `(bool, error)`），判空用 `len(verr) > 0`；
   `Arguments.ForName` 同样只返回一个值。
3. **想让列表字段生成逐条 resolver**（演示 N+1），gqlgen.yml 里要写 `resolver: true`：
   `models: Order: fields: user: { resolver: true, fieldName: Buyer }`。
   只写 `fieldName` 会直接映射结构体字段，不生成 resolver。
4. **`go mod tidy` 在模块里还没有任何 .go 文件时会把 require 清空**——先放占位 main.go 再 tidy。

## 复现要点

- 实验 A/B 的下游计数走 `GET /downstats?reset=1`，先预热一次再清零，避免把预热算进计数。
- 实验 A 耗时 4ms 而不是 20×3ms=60ms：**gqlgen 对列表字段是并发解析**（实验 G 用 30ms 延迟验证：
  20 次 × 30ms 只花 36ms）。所以 N+1 伤的不是这次请求的墙钟，是下游的连接数与压力。
- 实验 C5（未知字段）返回 400 而不是 200：那是本服务自己的静态校验护栏在执行前拒绝的；
  gqlgen 默认（不带这道护栏，走 `/graphql/raw`）对未知字段返回 422 + `GRAPHQL_VALIDATION_FAILED`（见实验 H）。
- 复验环境：本机 macOS / Apple M1 / Go 1.27.1；远程 Ubuntu 24.04 + Docker `golang:1.27.1-bookworm` 复跑，调用次数与失败回显一致。
- 数字会漂：这是单机回环 + 内存模拟下游。正文只引用「调用次数」（20 vs 1、101 vs 2、21 vs 1 次 HTTP），
  时间数字仅用于说明量级。
