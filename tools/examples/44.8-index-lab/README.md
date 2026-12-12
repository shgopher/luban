# 44.8 示例：索引维护 / 覆盖索引与 ICP / ORDER BY / change buffer / 哈希对照

对应节：[44.8 索引原理：B+ 树、哈希、覆盖索引、最左前缀](../../../v2/L4-组件与技术/44-数据库/44.8-索引原理.md)

本目录分两层证据：

- **原理版**：`code/principle.go`，7 个键、7 个哈希桶，`go run` 直接看等值与范围各扫几页；
- **生产版**：五组 MySQL SQL + 一组 PostgreSQL SQL，全部真实回显保存在 `raw/`。

## 跑法

```bash
# 原理版：不依赖任何数据库
go run code/principle.go | tee raw/principle.txt

# 生产版：一条命令起 mysql:8.0 → 灌数 → 跑四组实验 → 删本地容器
cd tools/examples/44.8-index-lab
bash code/run.sh                 # 默认端口 33199
PORT=34199 bash code/run.sh      # 端口被占时换一个
SKIP_CB=1 bash code/run.sh       # 跳过约 2 分钟的 change buffer 实验

# 第五组（哈希 / 前缀 / 失败路径 / 可退）：放在已有 idxlab 库的实例上跑
docker exec -i <container> mysql -uroot --force -t < code/05-hash-prefix-failures.sql

# 第六组（PG 显式哈希索引对照）
docker run -d --name <pg-container> -e POSTGRES_PASSWORD=pg448demo pgvector/pgvector:pg17
docker exec -i <pg-container> psql -U postgres < code/06-postgres-hash.sql
```

前置：Docker 可用、能拉 `mysql:8.0` 与 `pgvector/pgvector:pg17`；宿主机有 `mysql` 客户端。`run.sh` 用 `docker run --rm` 起**本地**容器并在 `trap` 里清理，只影响它自己创建的本地容器；远程实验容器按需自行保留，脚本不会去删。

| 文件 | 内容 | 原始回显 |
|---|---|---|
| `code/principle.go` | 有序叶子页 vs 哈希桶，手算 4 项与输出逐行对齐 | `raw/principle.txt` |
| `code/01-page-split.sql` | 5 万行 `CHAR(200)`，递增插入 vs 随机插入的叶子页数 | `raw/01-page-split.txt` |
| `code/02-covering-icp.sql` | 10 万行 `tuser`，覆盖 vs 回表、ICP 开 vs 关 | `raw/02-covering-icp.txt` |
| `code/03-order-by.sql` | `(a,b)` 索引上四种 `ORDER BY` 写法 | `raw/03-order-by.txt` |
| `code/04-change-buffer.sql` | 60 万行、192 字符随机二级索引键，逼出 `Ibuf` | `raw/04-change-buffer.txt`、`raw/04-ibuf-status.txt` |
| `code/05-hash-prefix-failures.sql` | MEMORY 哈希 / InnoDB B+ 树、前缀覆盖、三条失败路径、可退 | `raw/05-hash-prefix-failures.txt` |
| `code/06-postgres-hash.sql` | PG 17 的 `USING hash` vs `USING btree`，含删/建索引回退 | `raw/06-postgres-hash.txt` |

## 环境

远程 Ubuntu 24.04.1 / Docker 29.10.2；MySQL `mysql:8.0.46`，`innodb_page_size=16384`、`innodb_buffer_pool_size=128M`、REPEATABLE-READ；PostgreSQL 17.12（`pgvector/pgvector:pg17`）；原理版 Go 1.27.1（macOS）。正文只把毫秒数当背景，判断一律看 `type` / `key` / `rows` / `Extra` 四列。

## 本轮真实结果摘要

1. **插入顺序**：`seq_t` 747 叶子页 / 12.5MB，`rand_t` 1062 叶子页 / 19.5MB（+42% 页、+56% 字节）；`table_rows` 是采样值，会漂。
2. **覆盖与 ICP**：覆盖那条 `Extra=Using where; Using index`，索引层 `rows=10000`、外层 2000；回表那条 `Using index condition`，索引层 2000。ICP 开时索引层 `rows=2000`（7.62ms），关时 `rows=10000`（26.4ms）。重复跑毫秒数波动很大，行数稳定。
3. **ORDER BY**：`ORDER BY a,b` 与 `WHERE a=3 ORDER BY b` 都免排序；`ORDER BY b` 与 `WHERE a>3 ORDER BY b` 出现 `Using filesort`，后者 `rows=4800`。
4. **change buffer**：60 万行时数据 134.6MB + 索引 202.0MB，池 128MB；`Ibuf: size 352, ... 6252 merges, insert 41956`。小表（12 万行）批量插 2 万行仍是 `size 1, 0 merges`，普通/唯一索引物理读 +57/+67 页（早期同一镜像的一次运行，量级一致即可）。
5. **哈希与前缀**：MEMORY hash 等值 `type=ref`，范围 `type=ALL`；InnoDB B+ 树等值 `ref`、范围 `range`；PG 等值选 `kv_hash`、范围选 `kv_btree`。全字段索引 `Using index, key_len=258`，`email(18)` 是 `Using where, key_len=74`，仍回表。
6. **失败路径**：`ERROR 1071 (42000) Specified key was too long; max key length is 3072 bytes`；`ERROR 1062 (23000) Duplicate entry '10' for key 'u_t.uk'`；`LEFT(code,1)` 让 `type=ALL, possible_keys=NULL`。
7. **可退**：ICP 开关改回 `on`；`DROP INDEX code` 后等值查退成 `ALL`，加回后恢复 `ref`；PG `DROP INDEX kv_hash` 后走 `kv_btree`，建回后重新选哈希。

## 失败与降级

- 起容器失败最常见的原因是端口被占：`ERROR 2003 (HY000): Can't connect to MySQL server on '127.0.0.1:33xxx'`。换 `PORT=34199` 再跑。
- 语言环境导致 `mysql` 客户端不在 `PATH`：脚本已尝试加载 `/Applications/Docker.app/Contents/Resources/bin`。
- 只用 `SELECT` / `INSERT`，不改全局参数；会话变量 `optimizer_switch`、`cte_max_recursion_depth` 退出即失效。手工执行 `SET GLOBAL innodb_change_buffering='none'` 记得改回 `all`。
- `05-hash-prefix-failures.sql` 里两条 `CREATE TABLE` / `INSERT` 故意失败，必须用 `mysql --force` 才能跑完后面的可退验证。
