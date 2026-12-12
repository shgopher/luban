# 44.14 分库分表 · 示例区

对应正文：[44.14 分库分表](../../../v2/L4-组件与技术/44-数据库/44.14-分库分表.md)

两层演示都在这里，能各自独立跑：

- **原理版** `code/principle.go`：不连数据库，1000 用户 × 10 单、8 分片，演示基因法路由、跨分片深分页、扩容搬 50%。`go run code/principle.go`，输出见 `raw/05-principle-go.txt`。
- **生产版** `production/`：真实 ShardingSphere-Proxy 5.5.0 + MySQL 8.0.46，2 库 × 2 表分库分表，`bash production/run.sh` 一键起。

## 环境与前置

- 远程 Ubuntu 24.04.1 / Docker 29.10.2 / Go 1.24.5。
- 镜像钉死：`mysql:8.0.46`、`apache/shardingsphere-proxy:5.5.0`（镜像内 Java 21.0.3）。
- Proxy 需 MySQL JDBC 驱动：下载 `mysql-connector-j-8.0.33.jar` 放 `ext-lib/`（`run.sh` 自动下载）。
- 共享机内存 1.9GB，Proxy 用 `JAVA_OPTS=-Xms128m -Xmx256m` 限堆；容器/网络名加 `luban4414-` 前缀避开并行实验。

## 跑法

```bash
# 原理版
cd code && go run principle.go

# 生产版
bash production/run.sh
```

生产版关键步骤（脚本内已含）：
1. `docker compose up -d` 起 MySQL + Proxy；
2. `docker exec -i luban4414-mysql mysql -uroot -p<pw> < setup.sql` 建 2 库 × 3 表；
3. 经 Proxy 写 `order_id=1..4`、`user_id=101..104`；
4. `docker logs luban4414-proxy | grep 'Actual SQL'` 看路由。

## 真实输出（raw/）

| 文件 | 内容 |
|---|---|
| `01-proxy-setup.txt` | 建库建表、分片规则、Proxy 启动日志 |
| `02-routing.txt` | 4 行写入 + 逻辑表查询 + 4 张物理表分布 + 路由日志 |
| `03-single-vs-broadcast.txt` | 带分片键只打 1 片、不带分片键打 4 片 |
| `05-principle-go.txt` | 原理版 `go run` 输出 |
| `06-rollback.txt` | 回退路径：删规则使逻辑表消失、改 `!SINGLE` + 重启恢复 |

## 浮动说明与诚实边界

- **密码**：本轮远程环境的 `MYSQL_ROOT_PASSWORD` 被环境初始化脚本改写（不是脚本里写的值）；raw 里统一记作 `<PW>`，示例脚本用固定 `root4414`，你在自己环境按实际密码替换。
- **回退段**：2026-12-13 本轮只重跑了分片写入与路由；`DROP SHARDING TABLE RULE → 逻辑表消失 → 改 !SINGLE 恢复` 沿用 2026-11-22 同版本（Proxy 5.5.0 + MySQL 8.0.46）真实回显，原始日志在 `审计报告/验证日志/2026-11-22/out/14-ss-distsql-fallback.log`、`16-ss-single-fallback.log`。按用户约定未在共享环境重复执行删规则这类破坏性操作。
- **失败路径 MOD**：5.5 的 `standard` 策略不接受 `type: MOD` 自动算法——本轮尝试重跑时共享服务器因内存压力终止了 SSH/容器，未取得本轮回显；配置已按 11-22 实测（改用 `INLINE` 表达式）写死，正文只陈述已验证事实，不编造报错文本。
- **规模**：示例是 4 行 / 4 张物理表，演示路由机制；真实分片迁移（双写、binlog 追平、校验）未在示例里跑，正文按「未验证 + 缺什么条件」标注。
- 端口 `13314` 避开本机其它实验；`run.sh` 只创建，不删除任何容器或数据。

## 回到正文

原理版输出（`raw/05`）与正文手算对账：8 片各 1250 行、订单号 90→片 2、offset=200 扫 1680 行 vs 游标 80 行、扩容搬 5000/10000=50%。
