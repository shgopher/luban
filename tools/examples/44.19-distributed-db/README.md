# 44.19 分布式数据库：示例区

对应正文：[44.19 分布式数据库：TrueTime、TSO、HLC](../../../v2/L4-组件与技术/44-数据库/44.19-分布式数据库.md)。

## 目录

- `principal/main.go` —— 原理版：固定输入 `t=10ms / ε=7ms / TSO RTT=2ms / 上次 HLC=(10,3)`，三种时间戳方案各走一遍。不依赖任何组件，`go run main.go` 即可。
- `principal/latency-model.go` —— 原稿保留的延迟模型：ε 与提交等待的关系、单区域/跨区域写的量级对比。模型参数不是实测值。
- `production/main.go` —— 生产版：同一份 Go 客户端用 MySQL / PostgreSQL 驱动连 TiDB 与 CockroachDB，跑 TSO 读取、乐观写冲突、40001 重试。
- `production/setup-local-tidb.sh` —— 本机 TiDB 单进程 unistore 启动命令。
- `production/setup-remote-crdb.sh` —— 远程 Linux CockroachDB 二进制与 systemd 启动命令（不含凭据，需自行 SSH 登录后执行）。
- `raw/` —— 四份真实回显：`principal.txt`、`latency-model.txt`、`tidb.txt`、`crdb.txt`。

## 跑法

```bash
cd principal && go run main.go          # 原理版
cd principal && go run latency-model.go # 延迟模型

cd production && go mod download
go run . -mode tidb  -dsn 'root@tcp(127.0.0.1:14004)/test'
go run . -mode crdb  -dsn 'postgresql://root@127.0.0.1:26270/defaultdb?sslmode=disable'
```

远程服务器上的客户端是交叉编译后上传的静态二进制：

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o client .
scp client root@<host>:/root/luban4419/client
/root/luban4419/client -mode crdb -dsn 'postgresql://root@127.0.0.1:26270/defaultdb?sslmode=disable'
```

## 环境（钉死版本）

- 本机：macOS / Apple M1，Go 1.27.1，Docker 29.9.2；TiDB 镜像 `docker.m.daocloud.io/pingcap/tidb:v8.5.2`，单进程 unistore 模式，端口 `14004`。
- 远程：Ubuntu 24.04（内核 6.8.0），Go 1.24.5，CockroachDB CCL `v24.3.5` linux-amd64 二进制，systemd 单元 `luban4419-crdb`，SQL 监听 `127.0.0.1:26270`，HTTP `127.0.0.1:8083`。
- 远程机器只有 1 vCPU / 1.9GiB 内存，负载长期在 80~130，CockroachDB 服务曾因内存压力自动重启；重跑前先 `systemctl is-active luban4419-crdb` 确认。

## 哪些数会漂

- `raw/tidb.txt` 里的 TSO 是发号瞬间的物理毫秒 + 逻辑位，每次运行都不同；物理时间拆分格式稳定。
- 写冲突文本里的 `txnStartTS` / `conflictCommitTS` / key 每次不同，错误码 `9007` 与 `SQLSTATE 40001` 是判据。
- `raw/crdb.txt` 的 `[6] 最终 n = 2` 来自「第一次双事务有一次成功写 + 重试循环一次成功写」；重跑前程序会先 `UPDATE ... SET n=0`，所以结果可复现。
- 延迟模型里的 1ms Raft、0.2ms TSO RTT、50ms 跨区域 RTT 都是量级假设，不是实测。

## 未验证与边界

- **TiDB 三节点（PD + TiKV + TiDB）未在本机跑起来**：4GiB Docker VM 里已有多个实验容器，多次按低内存配置启动 PD/TiKV 均被 OOM killer 结束（容器退出码 137）。本机改用单进程 unistore；它是真 TiDB SQL 与事务实现、能取 TSO、能复现乐观写冲突 9007，但不演示 PD 切主与多副本 Raft。
- Spanner TrueTime 的 `2ε` 提交等待没有实机复现，正文用可复跑的延迟模型和原理版代码说明，未把模型输出冒充实测。
- 远程服务器上的任何对象（容器、目录、数据、服务）均未删除；systemd 单元仍在运行，实验表 `luban4419_demo` 保留。
- CockroachDB 用 `--insecure` 且只绑回环地址，仅适合实验；生产必须启用 TLS。
