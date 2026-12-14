# 24.9 事务模型选型：可运行示例

对应正文：[24.9 事务模型选型](../../../v2/L1-分布式原理/24-分布式事务/24.9-事务模型选型.md)。

- `principle/`：决策树写成纯 Go 函数，`go run .` 跑九个约束组合 + 同一场景三条路线的手算账。
- `production/`：真 MySQL 8.0.46 + `go-sql-driver/mysql v1.9.3`，把评审记录（约束 + 当初定的模型）落进 `tx249_decisions`，判定器读真库逐条对账；`-bad-steps` / 错误口令是两条失败路径，`-seed` 的 upsert 是回退，`-dry-run` 是库不可用时的只读视图。

## 跑法

原理版：

```bash
cd principle && go run . && go vet ./...
```

生产版（先有 MySQL 8.0.46，库 `lab249`，监听 `127.0.0.1:13349`；口令可改环境变量 `LUBAN249_DSN`）：

```bash
cd production && go build -o /tmp/luban249-prod . && go vet ./...
/tmp/luban249-prod -seed          # 建表 + upsert 9 条评审记录，不删除任何既有行
/tmp/luban249-prod                # 读真库逐条判定 + 与记录对账
/tmp/luban249-prod -dry-run       # 不连库、不写库的回退视图
/tmp/luban249-prod -future      # 在内存副本上模拟半年后的约束变化，标出 REVIEW
/tmp/luban249-prod -bad-steps     # 从 MySQL 取 steps=0 的坏记录 → rc=3
/tmp/luban249-prod -dsn 'root:wrong@tcp(127.0.0.1:13349)/lab249?parseTime=true'  # rc=2
```

远程复跑：源码放 `/root/luban249-model-selection-20261213/`，容器 `luban249-mysql`（宿主端口 13349），库 `lab249`；只创建、未删除任何既有远程对象。书稿正文把主机地址写成 `203.0.113.10`，口令不写入正文。

## 真实回显

`raw/local-principle.txt` 与 `raw/remote-principle.txt` 逐字一致（本机 Go 1.27.1 / darwin arm64，远程 Go 1.24.5 / linux amd64）：

```
== 九个约束组合走判定器 ==
✓ 同库两表转账                 → 本地事务
...
9/9 通过

== 同一场景三条路线 ==
2PC  持锁 66ms → 排队约 66 个事务，单行上限约 15 TPS
TCC  预留窗口 200ms → 冻结 200 件（占 1000 件库存的 20%）
本地消息表 异步扣减 → 冻结 0 件，但存在「已下单未扣库存」窗口
```

`raw/remote-raw.txt`：远程真库 seed + 判定，`9 条记录，0 条与判定器不一致`。

`raw/remote-failures.txt`：

```
== 失败路径1：steps=0 ==
ERR 约束不合法：steps=0（步骤数必须 ≥1，评审记录不能空着）
rc=3
== 失败路径2：错误口令 ==
ERR 连不上评审库：Error 1045 (28000): Access denied for user 'root'@'172.17.0.1' (using password: YES)
rc=2
== 对账发现不一致 ==
下单扣库存（防超卖）               TCC                        Saga                       DIFF
9 条记录，1 条与判定器不一致
== 回退：upsert 复原 ==
9 条记录，0 条与判定器不一致
== dry-run 回退视图 ==
9 条记录，0 条与判定器不一致
```

`raw/remote-future.txt`：半年后约束变化的两行 `REVIEW`——库存并回订单库后 TCC → 本地事务、商户回调变自有服务后最大努力通知 → 本地消息表 / 事务消息；其余七行 `SAME`。

`raw/local-production-dryrun.txt` 与 `raw/remote-production-dryrun.txt` 逐字一致。

## 口径与浮动说明

- 九条判定是**约束组合 → 模型**的映射，不含团队改造成本；同一个可行解在不同团队的成本可能差 3 倍，正文的成本对照表要另填。
- `66ms / 66 个排队 / 15 TPS / 200 件冻结 / 20%` 是固定输入的手算：1000 TPS、单 SKU 库存 1000 件、3 个服务各 20ms、两次跨机房 RTT 各 2ms、TCC 预留窗口 200ms。输入不变，输出不变；换成真实压测数据要重跑，不能拿这组数当生产承诺。
- MySQL 报错里的来源 IP（`172.17.0.1`）随 Docker 网络变化，正文只引用错误码 `1045` 与退出码。
- `ORDER BY scenario` 按中文排序，行序在不同 locale 下可能不同；对账看每行的 `OK/DIFF` 与最后一行计数，不看行序。
