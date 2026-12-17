# 55.4 数据库变更管理 · 可运行示例

对应节：[55.4 数据库变更管理](../../v2/L5-工程效能/55-发布与回滚/55.4-数据库变更管理.md)

正文里的 Go 状态机是摘录；这里给完整程序、生产版迁移文件与远程真实回显。

## 目录

- `main.go`：原理版状态机（纯标准库），六步演示 + 非法顺序拒绝 + 回填耗时估算。
- `prod/migrations/`：golang-migrate 用的六个迁移文件（baseline 建表、expand 加列、contract 删列各自 up / down）。
- `prod/run.sh`：本次远程验证实际执行的脚本（起 MySQL、跑迁移、双写演示、分批回填、校验、切读、可退与三条失败路径、清理）。
- `raw/01-remote-docker-go.txt`：原理版在远程 Docker 的真实输出。
- `raw/02-remote-docker-mysql.txt`：生产版在远程 Docker 的完整真实日志。

## 跑法

```bash
# 原理版：远程 Ubuntu 24.04 + Docker 29.10.2（golang:1.24-alpine，实测 Go 1.24.13）
docker run --rm -v "$PWD:/src" -w /src golang:1.24-alpine \
  sh -c 'go build -o mig main.go && ./mig'

# 生产版：同机 Docker + mysql:8.4.3 + migrate/migrate:v4.18.3
bash prod/run.sh
```

`prod/run.sh` 只创建 `luban554-mysql` 容器与 `luban554-net` 网络，结束前自行删除，不碰机器上既有容器。

## 复现什么

原理版与生产版使用同一组 8 行数据（`A@Example.com` … `h@example.com`）、同样的 `batch=3`：

- expand 后历史 8 行的新列为 NULL；
- 回填三批写入 3、3、2 行，累计 3/8 → 6/8 → 8/8；重跑第一批 `changed=0`；
- 校验 `total=8`、`null_new=0`、`mismatch=0`；
- 切读前 contract 被拒绝（REFUSED）；
- 生产版三条失败路径：过早 contract 让旧查询报 `ERROR 1054`，`down 1` 加回列但数据全 NULL；`NOT NULL` 无默认值让旧 INSERT 报 `ERROR 1364`；长事务下 `ALTER` 等元数据锁报 `ERROR 1205`；
- 可退：独立库 `shop_rb` 上 `down 1` 把 `email_norm` 列删掉、版本从 2 回到 1。

## 浮动说明

- 迁移耗时（如 `create_orders (684.516056ms)`）随机器负载浮动，版本号、字段、回填批次数与错误码稳定。
- MySQL 初始化首次启动约 32 秒才可通过 TCP 连接；脚本等待 TCP `SELECT 1` 连续成功，不会连到初始化期的临时实例。
- 生产版仅在本节远程环境实测过 MySQL 8.4.3 + golang-migrate v4.18.3；`gh-ost` / `pt-online-schema-change` 未安装、未实跑，正文未贴它们的执行回显。