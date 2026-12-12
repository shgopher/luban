# 44.1 存储引擎：B+ 树与 LSM 树 · 示例区

对应正文：`v2/L4-组件与技术/44-数据库/44.1-存储引擎B+树与LSM.md`

两层演示都在这里，原理版和生产版各自独立可跑。

## 环境（实测，数字出处）

远程 Ubuntu 24.04.1，Docker 29.10.2，MySQL 8.0.46（`mysql:8.0.46`），Go 1.24.5，Pebble v1.1.5。
原始回显全在 `raw/`，正文只摘录关键几行。

## 一、原理版（不涉及数据库）

```bash
cd principle && go run main.go
```

把「B+ 树点查读几页、LSM 点查查几层」数出来。输出见 `raw/principle-output.txt`，
六个数字都能手算对上：fanout=100 时 100/1万/100万 key 分别读 2/3/4 页；
三层 LSM 里 key=20 查 3 层、key=70 查 2 层、未命中 key=95 查满 3 层。

## 二、生产版 B+ 树（真实 MySQL InnoDB）

```bash
cd production/btree-mysql
bash run.sh      # 起 mysql:8.0.46，建表塞 5 万行，跑 EXPLAIN
bash teardown.sh # 删容器，连同数据一起清掉（可退）
```

`run.sh` 的输出存到 `raw/mysql-btree-full.txt`。要点：主键点查 `type=const / rows=1`，
二级索引 `type=ref / rows=10`，无索引字段 `type=ALL / rows=50001`；
`innodb_page_size=16384`；`.ibd` 文件 17825792 字节。
失败路径见 `raw/fail-paths.txt`（`ERROR 1062 Duplicate entry`、全表扫描）。

## 三、生产版 LSM（真实 Pebble v1.1.5）

```bash
cd production/lsm-pebble
bash run.sh      # GOFLAGS=-p=1 go run .，输出存 raw/pebble-lsm-full.txt
```

内存只有 1.9GB 时编译 Pebble 要 `-p=1` 限制并行，否则会 OOM（退出码 137）。
四个阶段：写 2 万条刷盘（7 个 SST、WAL 2.7MB、`w=1.1`）→ 覆盖写两遍逼出
compaction（`Compactions: 1`、L6 出现 183KB 文件、写 7.4MB 落 9.0MB）→
点读（`ErrNotFound` 1000/1000、`Table cache` 99.4%、`Filter utility 0.0%`）→
关闭重开（`replayed 0 keys`、点读成功）。
`raw/fail-paths.txt` 里还有双开同目录的真实报错 `lock held by current process`。

## 浮动说明

- MySQL 的 `rows` 是估算值，受统计信息影响，可能与文中差几行。
- Pebble 的 `Compactions` 计数、`estimated debt`、`in progress` 是后台线程的实时快照，
  每次跑可能差 1~2；`in` / `written` 的 MB 数稳定，`Filter utility` 在数据集小时稳定为 0%。
- EXPLAIN 的列名会随 MySQL 小版本变化，本文按 8.0.46 记录。

## 目录

```
principle/main.go                  原理版 Go 源码
production/btree-mysql/setup.sql   B+ 树建表 + EXPLAIN
production/btree-mysql/run.sh      起容器并跑
production/btree-mysql/teardown.sh 可退：删容器
production/lsm-pebble/main.go      LSM 四阶段 Go 源码
production/lsm-pebble/go.mod       钉死 pebble v1.1.5
production/lsm-pebble/go.sum
production/lsm-pebble/run.sh
raw/                               全部原始回显
```
