# 24.10 事务对象怎么沿 ctx 传递 (可运行复现)

对应正文：[24.10 本地事务的工程落地](../../../v2/L1-分布式原理/24-分布式事务/24.10-本地事务的工程落地.md)

本目录有两层：根目录是**原理版**（内存表，不依赖数据库）；`production/` 是**生产版**（GORM v1.31.2 + MySQL 8.0.46，真实回显）。

## 原理版：内存表跑出四种命运

用内存表模拟数据库，只依赖标准库，把 “事务对象传递” 的四种命运跑成可比的输出：

| 场景 | 写法 | 结果 |
|---|---|---|
| ① | 事务内两次写，第二次返回错误 | 全部回滚 |
| ② | 子函数把 ctx 换成 `context.Background()` | 子函数的写**逃出事务**，回滚后成孤儿行 |
| ③ | panic 且没有 `defer Rollback` | 数据未落库，但事务悬挂（`activeTx=1`，连接不归还） |
| ④ | 嵌套 `TX`（保存点） | 内层回滚，外层照常提交 |

### 跑法

```bash
cd tools/examples/24.10-txctx
go run .
```

无外部依赖、无数据库、无网络。

### 真实输出

```text
① 正确：事务内两次写，第二次失败 → 全部回滚
   已提交：[]  activeTx=0
② 子函数换成 Background → 事务丢失，留下孤儿行
   已提交：[uc_secret:s2]  activeTx=0
③ panic 且没有 defer Rollback → 事务悬挂
   已提交：[]  activeTx=1
④ 嵌套事务 = 保存点：内层回滚，外层提交
   已提交：[uc_user:u3]  activeTx=0
```

第 ② 行是本节的核心证据：`uc_secret` 落了库，而同一业务里的 `uc_user` 被回滚 —— 程序不报任何错。

### 假设与边界

- **这是结构模拟，不是 MySQL**：`Tx` / `Commit` / `Rollback` 被简化成 “暂存行追加进已提交列表”，用于说明事务对象必须一致；隔离级别、锁、MVCC 行为不在此例 (见 [44.10 事务与隔离级别](../../../v2/L4-组件与技术/44-数据库/44.10-事务与隔离级别.md))。
- **`activeTx` 是模拟的连接占用**：真实 GORM 里对应连接未归还连接池，长时间不释放会耗尽池子；这里只用来暴露 “既没提交也没回滚”。
- **输出完全确定**：无并发、无随机、无时间依赖，任何机器上输出一致。
- GORM 的真实行为 (`Transaction` 返回错误自动回滚、嵌套用保存点) 由 `production/` 在真实 MySQL 上验证。

## 生产版：GORM v1.31.2 + MySQL 8.0.46

### 前置与跑法

```bash
docker run -d --name luban2410-mysql -e MYSQL_ROOT_PASSWORD=luban2410 \
  -e MYSQL_DATABASE=luban2410 -p 13410:3306 mysql:8.0.46
cd tools/examples/24.10-txctx/production
LUBAN2410_DSN='root:luban2410@tcp(127.0.0.1:13410)/luban2410?parseTime=true' go run .
```

依赖钉死在 `go.mod`：GORM `v1.31.2`、`gorm.io/driver/mysql v1.6.0`、`github.com/go-sql-driver/mysql v1.9.3`；运行环境 Go 1.27.1 / darwin-arm64，Docker 29.9.2，MySQL 8.0.46。

### 真实输出（raw-local.txt）

```text
环境：MySQL 8.0.46 · GORM v1.31.2 · go-sql-driver/mysql v1.9.3
[1] 正确：ctx 传 tx
    Err=Error 3819 (HY000): Check constraint 'chk_secret_name' is violated.
    uc_user=0 行, uc_secret=0 行（两条全回滚）
[2] 失败路径①：子函数换成 context.Background()
    Err=模拟第二步业务校验失败，事务应回滚
    uc_user=0 行, uc_secret=1 行（孤儿：name=bob-key, user_id=1）
[3] 失败路径②：捕获 panic=panic between writes（没有 defer Rollback）
    活跃事务=1（information_schema.innodb_trx）, uc_user=0 行（未提交不可见）
    显式 Rollback 后 活跃事务=0（连接归还）
[4] 收尾：uc_user=0 行, uc_secret=0 行（下一次运行会先 reset）
    活跃事务=0
```

### 可退开关

```bash
go run . -dry-run   # 不连库，只打印将执行的三个场景（0 行改动）
go run . -cleanup   # 删除演示表 uc_user、uc_secret，回显 cleanup：已删除演示表 uc_user、uc_secret
```

正常 `go run .` 会先 `DROP TABLE IF EXISTS` 再建表，可重复运行；测试数据只在 `uc_user`、`uc_secret` 两张演示表里，不碰其他库表。

### 假设与边界

- 演示表 `uc_secret` 带 `CONSTRAINT chk_secret_name CHECK (name <> '')`，在 MySQL 8.0.16+ 才真正生效；用空名插入触发真实错误 `Error 3819`，而不是在 Go 里假造失败。
- 场景 [3] 的事务悬挂通过 `information_schema.innodb_trx` 观察，需要能用 `PROCESS` 权限（示例用 root 仅作本地实验，生产应使用最小权限账号）。