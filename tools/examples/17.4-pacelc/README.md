# 17.4 PACELC 示例区

对应节：[17.4 PACELC：分支取舍、提交延迟、陈旧窗口](../../../v2/L1-分布式原理/17-CAP与PACELC/17.4-PACELC.md)。

两个独立实验：

1. **原理版**：固定 RTT 模型，算「提交要等几个远端、等多久」；不联网、不取时间、不用随机数。
2. **生产版**：MySQL 8.0.46 一主一从，实测「等远端确认 / 不等 / 远端断开时超时降级」，含可退。

两组输入不同：原理版用人为固定的 RTT（0.5 / 1 / 30 / 80 / 200 ms），生产版用同机 Docker 网络的实际耗时（毫秒级）。正文已写明不能互相套用。

## 原理版

前置：本机 Go 1.27.1；远程复核用 Linux Go 1.24.5。

```sh
cd tools/examples/17.4-pacelc
go run main.go | tee raw.txt
```

真实回显见 [raw.txt](raw.txt)；远程回显见 [raw-remote.txt](raw-remote.txt)。两端输出逐字一致（`diff raw.txt raw-remote.txt` 无输出）。

手算口径：写需要 q 票，leader 自己算 1 票，所以还要 `q-1` 张远端票；把 RTT 从小到大排，取第 `q-1` 个值。例如两地三中心 2+1，`rtts=[0.5,30]`：q=2 时取第 1 个 = 0.5 ms；q=3 时取第 2 个 = 30 ms。

## 生产版

前置：Docker 29.10.2（远程）/ 29.9.2（本机），镜像 `mysql:8.0.46`。实验在远程 `root@189.24.91.75` 上完成。

```sh
ssh root@189.24.91.75
scp run.sh root@189.24.91.75:/tmp/
ssh root@189.24.91.75 'bash /tmp/run.sh'
```

脚本只创建网络 `luban174-net` 与容器 `luban174-src`、`luban174-rep`；不删除任何容器、镜像、目录或数据。重复运行请用新的 id，并把脚本里的容器名一起改掉。脚本用 `INSERT ... ON DUPLICATE KEY UPDATE`，重跑时请换新的值（例如 `v2b`），否则「没有变化」的行不会写进二进制日志，等待远端确认那一步测不出来。

关键回显见 [prod/raw-prod.txt](prod/raw-prod.txt)：

- EC（半同步 ON，等一个从库确认）：`insert_ms=3.69`，`yes_tx: 1 → 2`，主从都看到 `2=v2a`。
- EL（半同步 OFF，停 SQL 线程）：`insert_ms=3.00`，主库 `3=v3a`、从库仍是 `3=v3`；开回 SQL 线程后追平。
- P 分支选可用（停 IO 线程，超时 1 秒）：`insert_ms=1003.83`，`no_times: 7 → 8`，状态 OFF，从库落后一笔；恢复后状态 ON。
- 可退：参数回到 `enabled=OFF`、`timeout=10000`，主从最终一致。

口径提醒：`yes_tx` 统计的是从库**收到日志**的事务数，不是回放完成数；半同步「等一个从库」不是多数派 quorum，不能拿来演示少数派拒写。
