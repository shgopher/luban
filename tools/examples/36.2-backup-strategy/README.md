# 36.2 备份策略：示例区

对应正文：[36.2 备份策略](../../v2/L3-质量属性/36-灾备/36.2-备份策略.md)

## 跑法（本机，Go 1.27.1 + sqlite3 3.43.2）

```bash
cd tools/examples/36.2-backup-strategy
GO111MODULE=off go run principle/main.go          # 原理版：成本模型
GO111MODULE=off go run production/main.go          # 生产版：真备份真恢复
GO111MODULE=off go run production/main.go -dry-run # 可退：只打印计划不落盘
GO111MODULE=off go run production/main.go -case=missing # 全量备份缺失的失败路径
```

无第三方依赖：原理版只用 `fmt`；生产版用标准库驱动 `sqlite3` 命令行，不引入 Go SQLite 驱动。**不删远程对象**；生产版在 `os.MkdirTemp` 建临时目录，`defer os.RemoveAll` 只清理自己刚建的临时目录。

## 真实输出

- `raw/principle.txt`：四种策略的费用 / 恢复文件数 / RPO，与正文「原理版」逐行一致。
- `raw/production.txt`：两条轨道的真实回显——A 轨全量 + 两个增量（段间 checkpoint），B 轨全量 + 两个差异（不 checkpoint，WAL 累积）。
- `raw/dry-run.txt`：审计用计划输出，`-dry-run` 不写任何文件。

## 口径与浮动

- `sha256` 前 16 位和 `os.MkdirTemp` 的路径**每次运行都不同**（WAL 盐值随机、临时目录随机）；判读时看「期望值与实际值是否相等」，不要抄具体哈希。
- `fullA.db` 与 `fullB.db` 的 sha256 相同：两份全量源数据完全一致。
- `audit=missing` / `ship=missing` 表示这张表在这份恢复产物里不存在；这是增量链断段的可观察后果，不是程序报错。
- 生产版用 SQLite WAL 文件当「自上次备份以来的变化」：段间做 `PRAGMA wal_checkpoint(TRUNCATE)` 得到纯增量，不做 checkpoint 让 WAL 累积得到差异。换成 MySQL 时对应的是 binlog 位点与全量 + binlog 重放，原理相同、命令不同。
- `-verify=off` 只是演示「校验关掉会发生什么」，**不要在生产使用**：坏掉的那段 WAL 被静默跳过，恢复结果少一张表且不报错。
- `-case=missing` 跳过 `VACUUM INTO`，恢复时给出真实的 `open ... no such file or directory` 和 `no such table: base` 两条回显。

## 与正文的对应

| 正文小节 | 对应文件 |
|---|---|
| 原理版：把四种策略的账算一遍 | `principle/main.go` |
| 生产版：用 SQLite + WAL 真备份一次 | `production/main.go` |
| 失败路径、可退 | `production/main.go` 的 `-verify` / `-dry-run` / `-case` 三个开关 |
