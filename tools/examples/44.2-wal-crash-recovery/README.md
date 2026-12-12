# 44.2 WAL 与崩溃恢复 · 示例区

对应节：[44.2 存储引擎：WAL 与崩溃恢复](../../../v2/L4-组件与技术/44-数据库/44.2-WAL与崩溃恢复.md)

本区分两层，和正文的「原理版 / 生产版」一一对应：

- **原理版** `code/wal.go`：自造 WAL，40 行左右，`go run` 直接跑，演示追加 + fsync + SIGKILL 崩溃 + 前缀重放。不依赖任何真实组件。
- **生产版** `code/crash-recover.sh`：钉版 mysql:8.0.46，双一配置，真实 kill -9（`docker kill -s KILL`）后看 InnoDB 崩溃恢复。

## 环境

实测于远程 Ubuntu 24.04.1 / Docker 29.10.2 / Go 1.24.5 / mysql:8.0.46。本机若无 Docker，生产版可按脚本内的步骤在任意 Linux 主机复现；原理版只要有 Go 即可。

## 跑法：原理版

```bash
cd code
go build -o wal wal.go        # 或 go run wal.go write 5
./wal write 5                  # 写 5 条已提交记录，写半条后 SIGKILL 自杀
echo "exit code: $?"           # 137 = 128 + SIGKILL(9)
xxd wal.log                    # 末尾可见半条残片 "SET k"
./wal recover                  # 重放 5 条，遇到残片停止
```

真实输出见 `raw/principle-wal.txt`。关键数字：shell 退出码 137；`recovered=5`；hexdump 末行 `... 5345 5420 6b`（即 `SET k` 残片）。

## 跑法：生产版

```bash
bash code/crash-recover.sh     # 一键：建容器 → 建表插数据 → 未提交事务 → kill -9 → 重启 → 查数据
docker rm -f luban442-mysql    # 实验后清理
```

脚本内的等待函数用「日志出现 `ready for connections ... port: 3306`」判断正式 server 就绪——初始化阶段的临时 server 端口是 0，直接 `mysql -e` 会在建表完成前误判，这是实测踩过的坑。

真实输出见 `raw/principle-and-mysql-kill9.txt`，要点：

- 崩溃前 `Log sequence number 29637581` > `Last checkpoint at 29545919`，存在待恢复窗口。
- 退出码 137、`OOMKilled=false`（确认是被 SIGKILL 而非内存超限）。
- 日志出现 `Starting XA crash recovery...` → `XA crash recovery finished.`
- 重启后已提交的 id=1、2 仍在，未提交的 id=3 被回滚。
- 对照 `raw/mysql-flush2-control.txt`：`innodb_flush_log_at_trx_commit=2` 下 kill -9 不丢已提交事务（OS 缓存仍在），只有整机掉电才会丢——这是 =2 与 =1 的真实安全边界。

## 数字浮动说明

LSN 是递增的日志序列号，每次重建容器、每次插入都会不同，正文里贴的 29637581 / 29545919 是本次实测值，读者复跑时会看到另一组数——重点是「checkpoint < LSN」这个关系，不是绝对数值。退出码 137、恢复前后行数（2→2，id=3 不出现）是稳定可复现的。

SIGKILL 的进程号、时间戳每次都变；`recovered=5` 由 `wal write` 的参数决定，会随参数变化。
