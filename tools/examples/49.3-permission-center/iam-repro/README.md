# 49.3 iam 真机复现（单机全链路）

本目录把 49.3 正文里对 [marmotedu/iam](https://github.com/marmotedu/iam) 的“源码静态核对”升级为**真实运行复现**：
真实 MySQL + Redis + iam-apiserver + iam-authz-server + iam-pump + MongoDB，单机单节点，不是集群。

- iam 源码副本：`<repo>/.cache/iam-src`（从只读仓库 `47b3fa9` `cp -R`，不提交）
- 二进制：`<repo>/.cache/iam-bin`
- 运行日志/pid：`<repo>/.cache/iam-run`
- MySQL datadir：`<repo>/.cache/iam-mysql`
- MongoDB datadir：`<repo>/.cache/iam-mongo44`

## 一键复现

```bash
cd tools/examples/49.3-permission-center/iam-repro
./run.sh
```

脚本依次做 8 步：构建 → 证书/配置 → MySQL 3308 → Redis 6391 → apiserver(18080/18081/18443) →
authz-server(19090/19443) → 通知/伪造通知/无对账 → 审计链 Redis→pump→Mongo(27018)。
运行结束自动停掉本脚本起的进程（`KEEP=1 ./run.sh` 可保留现场）。

只停进程：

```bash
./run.sh stop
```

## 端口

| 组件 | 端口 |
|---|---|
| MySQL | 3308 |
| Redis | 6391 |
| MongoDB | 27018 |
| iam-apiserver HTTP / gRPC / HTTPS | 18080 / 18081 / 18443 |
| iam-authz-server HTTP / HTTPS | 19090 / 19443 |
| iam-pump healthz | 17070 |

## 注意事项

1. **构建必须 `GOWORK=off`**：iam 自带 `go.work`，Go 1.27 在 workspace 模式下不允许 `-mod=mod`，会报
   `go: -mod may only be set to readonly or vendor when in workspace mode`。`run.sh` 已设置。
2. **iam-pump 的 MongoDB 版本**：pump 用 `github.com/vinllen/mgo`（legacy OP_QUERY），
   实测连 Homebrew MongoDB **8.2.9** 一直 `no reachable servers`；`run.sh` 使用
   **MongoDB 4.4.29 x86_64 + Rosetta**（macOS arm64），首次运行会下载约 60MB 到 `.cache`。
3. **管理员密码**：schema 里的 `admin` 用户密码是 `Admin@2021`（`Admin@2020` 会返回
   `incorrect Username or Password`）。
4. **证书**：仓库自带的 `configs/cert/iam.pem` 由 `kubernetes-ca` 签发，没有对应 CA，不能直接用于
   apiserver 的 gRPC TLS 与 authz-server 的 `client-ca-file`。`run.sh` 用 openssl 现场生成
   CA + `SAN=IP:127.0.0.1,DNS:localhost` 的 server 证书。
5. 本目录的 `config/*.yaml` 是端口/路径覆盖文件；`run.sh` 会把仓库绝对路径替换后复制到
   `.cache/iam-run/config/`。`certs/`、`evidence/` 都是复现产物，不提交。

## 文件

| 文件 | 说明 |
|---|---|
| `run.sh` | 一键复现脚本（含失败路径与断言输出） |
| `REPORT-iam.md` | **实测报告**：环境、逐步命令/真实输出、P0 逐条核实、卡点、正文改写建议 |
| `config/*.yaml` | apiserver / authz-server / pump 的配置覆盖 |
| `probes/lock_probe_test.go` | 缓存读锁互斥的 `_test.go`（复制进 `.cache/iam-src` 运行） |
| `evidence/*.txt` | 本次运行的原始输出摘录（见 REPORT 末尾索引） |

结论先行：**通知链路与审计链路都跑起来了**；发布体无有效签名、消费端不验签、伪造通知被接受、
无周期性对账、审计先删后写、缓存读锁互斥六条 P0 全部被运行证实。唯一环境卡点是 pump 的
mgo 驱动与 MongoDB 8.x 不兼容。
