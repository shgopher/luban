# 44.31-backup-ha：MySQL 全量 + binlog PITR 与 MGR 三节点实测

对应正文：[44.31 MySQL 备份恢复与高可用](../../../v2/L4-组件与技术/44-数据库/44.31-MySQL备份恢复与高可用.md)。

镜像：`docker.m.daocloud.io/library/mysql:8.0.46`（Oracle Linux 精简镜像，容器内**没有** `mysqlbinlog`，PITR 重放使用宿主机 Homebrew mysql client 的 `mysqlbinlog`）。

## 文件

| 文件 | 用途 |
|---|---|
| `setup_backup.sh` | 起单机 `mysql-bk`（127.0.0.1:13306，GTID/ROW binlog），等待就绪 |
| `run_backup.sh` | 全量 mysqldump → 记录 binlog 起点 → 业务变更 → 记录终点 → DROP TABLE → 恢复全量 → `mysqlbinlog --start-position --stop-position` PITR → 校验 |
| `raw_backup.txt` | 上述实测原始回显（count=3, sum=850.00） |
| `setup_mgr.sh` | 起 3 个 MySQL 容器 `mgr1/2/3`（docker 网络 `mgr-net`，端口 13311–13313，GTID/ROW/checksum NONE） |
| `run_mgr.sh` | 安装 MGR 插件、配置、RESET MASTER、引导三节点；写入/只读验证；kill 主节点验证选主；重启原主验证重入 |
| `raw_mgr.txt` | MGR 实测原始回显（~22s 选出新主，mgr1 重入为 SECONDARY） |
| `teardown.sh` | 删除两个单机/三节点容器、数据卷、`mgr-net` 和临时 binlog |

## 复跑

```bash
export PATH=/opt/homebrew/bin:/opt/homebrew/opt/mysql/bin:/Users/shgopher/.docker/bin:$PATH
cd tools/examples/44.31-backup-ha
bash setup_backup.sh && bash run_backup.sh > raw_backup.txt 2>&1
bash setup_mgr.sh && bash run_mgr.sh > raw_mgr.txt 2>&1
bash teardown.sh
```

## 注意

- 本机首次跑 MGR 时踩过的真实坑：初始化 GTID 未清空（`This member has more executed transactions...`）、恢复通道 `caching_sha2_password` 需要公钥/SSL、`group_replication_member_expel_timeout` 默认导致 UNREACHABLE 主不驱逐；`run_mgr.sh` 已包含修复。
- `SET GLOBAL` 配置在容器重启后丢失，脚本在重启 `mgr1` 后重新下发；生产应写 `my.cnf`。
- 物理备份（XtraBackup）、MHA、Orchestrator、InnoDB Cluster 未在本机跑，正文已标注未验证边界。
