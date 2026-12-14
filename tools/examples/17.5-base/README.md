# 17.5 BASE 与柔性事务：可运行示例

对应正文：[17.5 BASE 与柔性事务](../../../../v2/L1-分布式原理/17-CAP与PACELC/17.5-BASE与柔性事务.md)。

两层演示都有真实回显，没有伪代码：

- `principle/main.go`：不依赖外部组件，`go run` 复现「1 万单、3% 回调丢失、5% 重复、幂等吸收 + 超时查询补偿后 0 不一致」。固定种子 7，`raw/local-principle.txt` 与 `raw/remote-principle.txt` 两端逐字一致。
- `production/`：真 MySQL 8.0.46 + `database/sql` + `github.com/go-sql-driver/mysql v1.9.3`，四张表（订单、网关权威结果、回调事件、补偿流水），演示显式状态机、唯一键幂等、超时对账、失败单追加补偿流水。重复回调撞真实 `ERROR 1062`，拒连退出码 2，`--dry-run` 只打印计划不连库。
- `raw/`：本机与远程原始回显，文件名即环境；正文里的数字从这里摘录。

## 跑法

```bash
# 原理版：不需要 Docker / MySQL
cd principle && go run main.go

# 生产版：本机新建 MySQL 8.0.46（13375 端口未占用时）
docker run -d --name luban175-mysql -p 13375:3306 \
  -e MYSQL_ROOT_PASSWORD=base175root -e MYSQL_DATABASE=base175 \
  -e MYSQL_USER=base175 -e MYSQL_PASSWORD=base175 mysql:8.0.46
cd production && go run .                 # 正常路径 + 重复回调 1062
go run . --dry-run                        # 可退：只打印计划，不连库不写行
LUBAN175_DSN='base175:base175@tcp(127.0.0.1:1)/base175?parseTime=true' go run .  # 拒连，退出码 2
```

程序只 `CREATE TABLE IF NOT EXISTS` 并用 `ON DUPLICATE KEY UPDATE` 把固定三单钉回初值；不删任何表、行或库。每次运行的 id 固定为 `o-1/o-2/o-3`、`evt-1`，所以两端回显可以逐字对拍。

## 两端环境

- 本机：Go 1.27.1 / darwin-arm64 / MySQL 8.0.46（Docker `luban175-mysql`，端口 13375）。
- 远程：Go 1.24.5 / linux-amd64 / MySQL 8.0.46（Docker `luban175-mysql`，端口 13375；工作目录 `/tmp/luban175-verify/`）。
- 两端原理版、生产版、拒连失败路径回显逐字一致。远程只新建容器与目录，未删除任何已有内容；用户提供的口令未使用、未落盘。
