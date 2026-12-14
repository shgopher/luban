# 21.4 Multi-Paxos 示例区

对应：[21.4 Multi-Paxos](../../../v2/L1-分布式原理/21-共识与选主/21.4-Multi-Paxos.md)

## 原理版

```bash
cd principle && go run .
```

三张 acceptor 票表示一个 slot，多数派=2；值用 `1=a, 2=b, 3=c, 4=X` 记。真实回显见 [`raw/principle-local.txt`](raw/principle-local.txt) 与 [`raw/principle-remote.txt`](raw/principle-remote.txt)，两端逐字一致：

```text
L1：slot1..3 chosen=[a b c]，A3 掉线
跳过阶段1：slot3 chosen=X（已选定的 c 被覆盖）
先跑阶段1：继承 c，slot3 chosen=c
```

手算对账：L1 给 slot1/2/3 分别写 a/b/c，只有 A1、A2 接受，2/3 已达多数派；L2 用编号 10 直接写 X 会把 slot3 改成 X；先 `prepare(10)` 学到最高编号 `(3, c)` 再接受 c，slot3 仍是 c。

## 生产版

环境：MySQL 8.0.46（本机 Docker `luban222-mysql` / 127.0.0.1:13371 / 库 `lab214`；远程 `luban225-mysql` / 127.0.0.1:13375 / 库 `lab214`），Go 1.27.1（darwin/arm64）与 Go 1.24.5（linux/amd64）。

```bash
# 只新建自己的库和表；表已存在时复用，不删除任何既有对象
CREATE DATABASE IF NOT EXISTS lab214 CHARACTER SET utf8mb4;
CREATE TABLE IF NOT EXISTS lab214.mp214_acceptors (
  a VARCHAR(8) NOT NULL, slot INT NOT NULL,
  promised INT NOT NULL DEFAULT 0, an INT NOT NULL DEFAULT 0,
  av VARCHAR(32) NOT NULL DEFAULT '', PRIMARY KEY(a,slot)
) ENGINE=InnoDB;

cd production && go build -o mp214 .
export MP214_DSN='root:<口令>@tcp(127.0.0.1:13371)/lab214?parseTime=true'

./mp214 setup              # UPSERT 复位 3 acceptor x 4 slot
./mp214 steady             # L1 写 a/b/c，A3 掉线；slot3 已选定未学习
./mp214 recover            # L2 先 prepare 学到 (3,"c")，再接受 c
./mp214 write 4 d 10       # 稳态 leader 跳过阶段 1
./mp214 stale              # 编号 9 被拒，rc=3
./mp214 show               # 逐 slot 看三张票与 chosen
./mp214 write 4 z 11 dry   # dry-run，不写库，rc=0
./mp214 setup && ./mp214 steady && ./mp214 skip && ./mp214 show
                           # 错误路径：跳过阶段 1 覆盖 slot3
```

完整回显：[`raw/local.txt`](raw/local.txt)、[`raw/production-remote.txt`](raw/production-remote.txt)（去掉环境首行后逐字一致）；失败路径：[`raw/fail-local.txt`](raw/fail-local.txt)、[`raw/fail-remote.txt`](raw/fail-remote.txt)。

| 场景 | 命令 | 真实结果 | rc |
|---|---|---|---|
| 稳态 + 恢复 | `setup` → `steady` → `recover` | `学到最高编号 (n=3,v="c")` → `chosen[slot3]="c"` | 0 |
| 稳态写新 slot | `write 4 d 10` | A1、A2 接受，`chosen="d"` | 0 |
| 陈旧编号 | `stale` | `A1 在 slot4 已承诺 n=10，拒绝陈旧编号 n=9` | 3 |
| 演练可退 | `write 4 z 11 dry` | `未写库（可退，rc=0）` | 0 |
| 错误路径 | `setup` → `steady` → `skip` | `chosen[slot3]="X"`，已选定的 c 被覆盖 | 0（演示的是错误做法，程序如实报告） |
| 缺 DSN | `env -u MP214_DSN ./mp214 setup` | `MP214_DSN 未设置` | 2 |
| 错口令 | `MP214_DSN='root:wrong@...'` | `Error 1045 (28000): Access denied` | 2 |

## 边界与浮动说明

- `setup` 用 `INSERT ... ON DUPLICATE KEY UPDATE`，**不执行 DELETE / TRUNCATE**；只动 `lab214.mp214_acceptors` 这张自建表。
- 程序不打印时间、随机数和客户端 IP；两台机器的核心回显逐字一致。失败回显里的 `192.168.65.1` / `172.17.0.1` 是 MySQL 看到的客户端地址，随网络环境变化。
- 这是协议账本的演示，不是可直接上生产的 Paxos 库：真实系统还要补选主、租约、成员变更与快照（见正文对应小节）。
- 两端均跑过 `go vet ./...`，无输出。远程只在 `/tmp/luban214-remote-20261213/` 新建目录与文件，未删改任何既有对象；用户提供的 SSH 口令未使用、未落盘（公钥认证）。
