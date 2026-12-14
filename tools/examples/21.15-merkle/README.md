# 21.15-merkle：哈希链与 Merkle 证明（原理版 + 生产版）

[21.15 可验证数据结构：哈希链、Merkle 树、UTXO 账本](../../../v2/L1-分布式原理/21-共识与选主/21.15-可验证数据结构：哈希链与Merkle树.md) 的配套代码。两层互不依赖：

| 目录 | 回答的问题 | 内容 |
|---|---|---|
| `principle/` | 它怎么动 | 纯 Go：4 条记录的哈希链 + 8 笔交易的 Merkle 树、兄弟证明路径、逐层变化统计；不装任何组件即可跑 |
| `production/` | 它怎么上线 | Go `database/sql` + MySQL 8.0.46：哈希链审计表、Merkle 根锚点、篡改检测、恢复与只读检查 |
| `raw/` | 真实回显 | 本机与远程各两份逐字一致的原始输出 |

## 跑原理版

```bash
cd tools/examples/21.15-merkle/principle
export GOCACHE=$PWD/../../../.cache/gocache   # 沙箱里 GOCACHE 不可写时才需要
go vet ./... && go run .
```

真实输出：[raw/principle-local.txt](raw/principle-local.txt)（go1.27.1/darwin/arm64，Apple M1）与 [raw/principle-remote.txt](raw/principle-remote.txt)（go1.24.5/linux/amd64），两端逐字一致。关键数字：

```text
merkle root = 00c44ac866986502024c56baf8a3fd1f010819c810c62746b0e85601039a478c
第 4 笔交易的兄弟路径（自底向上，各取前 12 位）= 4594f91d9d26 032c1aa02fc4 09c9c3d7397f
证明路径长度 = 3 个哈希
手算重算路径：叶子=9a2428542886 → 第1步=4adf72680e74 → 第2步=5e61c2890971 → 第3步=00c44ac86698
把第 3 条改成 c:refund 9 → 第一个不同的 id 下标 = 2，需重算 2 个哈希（共 4 条）
```

读法：8 笔交易 → 8 个叶子、4 层（8→4→2→1），证明 3 个哈希 = `log2(8)`；改第 4 笔，每层只有 1 个节点变，共 4 个哈希要重算，对照 8 个叶子就是 `O(log n)` 与 `O(n)` 的差别。

## 跑生产版

前置：本机或远程有 Docker，能起 `mysql:8.0.46`，端口 13376 空闲。密码不写进书稿，用环境变量传：

```bash
docker run -d --name luban2215-mysql \
  -e MYSQL_ROOT_PASSWORD='<密码>' -e MYSQL_DATABASE=lab2215 \
  -p 127.0.0.1:13376:3306 mysql:8.0.46
cd tools/examples/21.15-merkle/production
export LUBAN2215_DSN='root:<密码>@tcp(127.0.0.1:13376)/lab2215?parseTime=true'
sh run.sh
```

驱动钉在 `github.com/go-sql-driver/mysql v1.9.3`；`run.sh` 按 seed → verify → tamper → verify → restore → verify → dry-run → bad-auth 跑，编译后的二进制放 `${TMPDIR:-/tmp}/luban2215-prod`，所以退出码能如实反映程序返回值。真实输出：[raw/production-local.txt](raw/production-local.txt) 与 [raw/production-remote.txt](raw/production-remote.txt)，两端逐字一致。

| 场景 | 命令 | 真实结果 |
|---|---|---|
| 正常 | `./prod seed` → `./prod verify` | 8 行审计事件、1 行锚点，根 `00c44ac8…`，rc=0 |
| 越权篡改 | `./prod tamper` → `./prod verify` | 链报「从第 4 条开始不吻合」，根由 `00c44ac8…` 变 `4eb4b144…`，rc=3 |
| 错误密码 | `./prod bad-auth` | `Error 1045 (28000): Access denied for user 'root'@'172.17.0.1'`，rc=2 |
| 可退 | `./prod restore` → `./prod verify` | 第 4 条写回原值并重算后继哈希，verify rc=0 |
| 只读检查 | `./prod dry-run` | 只读查版本、行数与锚点根，不写库，rc=0 |

## 假设与浮动

- 交易与审计记录均硬编码，没有随机数、没有时间，所以哈希与根每次运行完全相同（十六进制逐字节可比）。
- 树高与证明路径长度由结构决定，不随机器变；只有哈希算法改变才会让根值变。
- 奇数个叶子时最后一个复制一份与自己配对（`r = i`）；本例 8 个叶子是满二叉树，走不到这条分支。
- 建表用 `IF NOT EXISTS`、写入用 `ON DUPLICATE KEY UPDATE`，重复运行只覆盖本演示的 8 行与 1 行锚点，不删除其它对象。
- 演示里的锚点表和审计表在同一个 MySQL 实例；真实系统要把根写到独立信任域（共识 / 可信时间戳 / WORM），写权限靠签名与准入。Merkle 只保证内容与根对应，不保证谁有权写。
