# 44.13 生产版原始输出

| 文件 | 环境 | 说明 |
|---|---|---|
| `experiments.txt` | 远程 Ubuntu 24.04 / Docker 29.10.2 / MySQL 8.0.46，容器 `luban4413-src2`、`luban4413-rep3`、`luban4413-single` | 第一轮完整输出。E3 故意保留了 F4 的真实退化回显：打开从库半同步开关后没重启 IO thread，`Rpl_semi_sync_source_clients=0`、第一条写 `yes_tx=0`、`no_tx=1`。E5 的 `WAIT` 用的是只取了 GTID 集合最后一行的脚本，返回 1 是测量脚本的问题，不是复制失败。 |
| `local-experiments.txt` | 本机 Docker 29.9.2 / MySQL 8.0.46，容器 `luban4413-local-src`、`luban4413-local-rep`、`luban4413-local-single` | 修正后的完整输出：E3 打开开关后重启 IO thread，`yes_tx` 随正常写增长，超时写让 `no_tx` 增长、`elapsed_ms≈1200`；E5 用 `REPLACE(@@GLOBAL.gtid_executed, CHAR(10), '')` 拼回多行 GTID，旧主接回后 `WAIT=0` 且拿到 `promoted-write`。 |

两份输出都来自 [`run-experiments.sh`](../run-experiments.sh)，脚本只做创建、读取和写入，不删除远程容器、镜像、文件或数据库数据。重跑时用 `SRC` / `REP` / `SINGLE` 环境变量指定自己的容器名，避免和已有实验冲突。
