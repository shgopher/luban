# 69.4-edgequeue：断网续传（WAL + ack 水位 / SQLite outbox）

[69.4 边缘计算与断网续传](../../../v2/L4-组件与技术/69-物联网/69.4-边缘计算与断网续传.md) 的配套代码，分两层：

- **原理版（纯 Go 标准库）**：追加写 WAL + 独立 ack 水位 + 重放，三条不变量——只认 CRC 完整帧、ack 只增不减、重放从 `ack+1` 开始。
- **生产版（SQLite 3.45.3，Alpine 3.20 容器）**：WAL 模式的 outbox 表 + 独立 outbox_ack 水位，跑通重复 seq 幂等、`kill -9` 崩溃恢复、备份恢复可退与空间账。

## 复现（Docker，即用即删）

```bash
cd tools/examples/69.4-edgequeue

# 原理版：go test -race -v + 基准（golang:1.27.1-bookworm）
docker run --rm -v "$PWD":/w -w /w golang:1.27.1-bookworm bash -c \
  'gofmt -l .; go vet ./...; go test -race -v ./...; go test -run "^$" -bench . -benchtime 500x -count 5'

# 生产版：SQLite outbox 六个场景（alpine:3.20，容器内 apk add sqlite；数据全在容器 /tmp）
docker run --rm -v "$PWD":/w -w /w alpine:3.20 sh -c \
  'apk add --no-cache sqlite >/dev/null && sh prod/verify.sh'
```

也可以直接跑 `./run.sh`（顺序执行上面两条并把重跑输出写到 `raw/rerun-*.txt`），`./teardown.sh` 清掉重跑产物。容器都是一次性的 `--rm`，跑完不留容器、不留数据文件。生产版需要容器能访问 `apk` 源来装 `sqlite`。

## 真实输出（远程 Ubuntu 24.04.1 LTS · Docker 29.10.2 · 1 vCPU AMD EPYC 7K62 · 1968 MB）

全部原始回显在 `raw/`：

- `raw/00-env.txt`：宿主机、Docker、镜像与 Go/SQLite 版本
- `raw/01-principle-test.txt`：`gofmt_rc=0`、`vet=OK`、四个测试全 PASS（4.796s）
  - `TestCrashResumeExactlyOnce (3.03s)`：崩溃前 `lastSeq=1000 ack=500`，恢复后重放 500 条并续写 1001
  - `TestTornTail (0.34s)`：截掉尾部 5 字节，`valid=6129 字节，可重放 99 条，lastSeq=99`
  - `TestAckMonotonic (0.01s)`、`TestCompact (0.34s)`：`318893 B → 31901 B（10.0%），剩余未确认 100 条`
- `raw/02-principle-bench.txt`：5 组 `-benchtime 500x`
  - `BenchmarkAppendFsync`：16.8–23.8 ms/op，中位数 21.2 ms/条（约 47 条/秒）
  - `BenchmarkAppendNoFsync`：13.5–50.5 µs/op，中位数 26.0 µs/条（约 38,500 条/秒）
  - 中位数相差约 815 倍；共享 1 vCPU 虚机抖动大，换机器看量级即可
- `raw/03-prod-sqlite.txt`：SQLite 生产版六段输出（`sqlite3 3.45.3`）
  - `journal_mode=wal synchronous=2`
  - 重复 seq：`UNIQUE constraint failed: outbox.device_id, outbox.seq (19)`；`ON CONFLICT DO NOTHING` 后 `changes=0 rows_for_1001=1`
  - `kill -9`（rc=137）：`integrity_check=ok`、`rows=11 max_seq=1011`、`ack=1005`、`replay=6 first=1006 last=1011`
  - 可退：备份 `backup_bytes=20480`；误改后 `rows=8 max_seq=1008 ack=1000`；恢复后 `rows=11 max_seq=1011 ack=1005`；重放重复 1001 `changes=0`
  - 清理：`remaining=6 min_seq=1006 max_seq=1011`；`wal_checkpoint(TRUNCATE)` 返回 `0|0|0`
  - 空间账：1000 条 × 200B 载荷 `db_bytes=274432`（67 页 × 4096 B，约 274 B/条）

## 注意事项

- `kill -9` 只杀进程，操作系统的页缓存还在，**不能**用它证明「拔电不丢」；掉电安全靠 `PRAGMA synchronous=FULL`（数值 2）与 `fsync`。
- 不要把 SQLite 数据库放在 NFS 等网络盘上；WAL 依赖本地文件系统的锁与共享内存。
- 原理版基准在共享虚拟机上波动明显，正文取 5 组中位数并只看量级；本地 macOS APFS 与 Linux 容器的绝对毫秒数会不同。