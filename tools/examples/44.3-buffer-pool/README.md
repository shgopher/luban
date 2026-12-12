# 44.3 缓冲池与页面管理 · 示例区

对应节：[44.3 存储引擎：缓冲池与页面管理](../../../v2/L4-组件与技术/44-数据库/44.3-缓冲池与页面管理.md)

两层演示都在这里：

- **原理版** `principle/main.go`：纯 Go、零依赖，4 页框手算 LRU 与“冷热 LRU”的命中/miss 差。
- **生产版** `production/`：MySQL 8.0.46 的 InnoDB，32MB 缓冲池，灌一张 180MB 的表量真实命中率、扫描污染、5/8+3/8 老区、时间戳防护。

## 环境

远程 Ubuntu 24.04.1，Docker 29.10.2，MySQL 8.0.46（`mysql:8.0.46`），预览用 Go 1.27.1（容器里 1.24.5）。缓冲池 33554432 字节（32MB），页 16384 字节，`innodb_old_blocks_pct=37`，`innodb_old_blocks_time=1000`（毫秒），`innodb_buffer_pool_instances=1`，chunk = 32MB。

## 跑法

原理版（本机即可，无需 Docker）：

```bash
cd principle && go run main.go
```

生产版（在一台有 Docker 的 Linux 上）：

```bash
# 1 起库：32MB 池，时间戳防护开启
docker run -d --name luban443-mysql -e MYSQL_ROOT_PASSWORD=Luban443Demo \
  mysql:8.0.46 \
  --innodb-buffer-pool-size=32M --innodb-old-blocks-pct=37 \
  --innodb-old-blocks-time=1000 --innodb-buffer-pool-instances=1
# 等 ready
until docker exec luban443-mysql mysqladmin -uroot -pLuban443Demo ping >/dev/null 2>&1; do sleep 1; done

# 2 灌数（约 34 秒，注意 docker exec 必须带 -i 才能传 stdin）
docker cp production/setup.sql luban443-mysql:/tmp/setup.sql
docker exec -i luban443-mysql mysql -uroot -pLuban443Demo < production/setup.sql

# 3 建热点读存储过程
docker cp production/hotproc.sql luban443-mysql:/tmp/hotproc.sql
docker exec -i luban443-mysql mysql -uroot -pLuban443Demo < production/hotproc.sql

# 4 跑全部实验（工作集对比 + 扫描污染 + 时间戳开关），结果打到 stdout
bash production/run_experiments.sh

# 5 失败路径
bash production/failures.sh
```

原始回显（本次真跑，逐行可核对正文数字）：

- `raw/principle-output.txt`：原理版输出。
- `raw/buffer-pool-experiments.csv`：所有 `SNAP` 行，字段顺序为 `free,dbpages,oldpages,made_young,not_young,gets,hit_permille,ym_rate,nym_rate`。
- `raw/failures.txt`：三条失败路径的报错与池大小对齐回显。

## 关键数字（正文引用处）

| 现象 | 实测值 |
|---|---|
| 小工作集 200 id（约 3MB）读 2 万次 | `HIT_RATE` 944‰ → 1000‰，`FREE_BUFFERS` 1040 → 1004 |
| 中工作集 2 万 id（约 16MB）读 2 万次 | `HIT_RATE` 945‰ → 977‰，`FREE_BUFFERS` 1049 → 0 |
| 默认防护下一次全表扫描 | `HIT_RATE` 1000‰ → 588‰，已占页框 1036 → 2042 |
| 扫描后老区占比 | `oldpages/dbpages` = 773/2042 = 37.9%（对应 `pct=37`≈3/8） |
| 时间戳防护在工作 | 默认 `guard=1000` 回读后 `not_young=16605`；`guard=0` 时 `not_young=0`、`made_young=6` |
| 失败：改页大小 / 实例数 | `ERROR 1238 ... read only variable` |
| 失败：请求 40MB 池 | 静默对齐到 67108864（64MB，chunk=32MB 的整数倍） |

## 浮动说明

- `HIT_RATE`、`NUMBER_PAGES_GET` 是累计计数器，冷启动基数随 MySQL 启动内部读浮动（本次 944~945‰），**要看趋势不看绝对值**；正文只引用趋势与差值。
- `HIT_RATE=1000‰` 是封顶值（等价于 100% 命中），不是“每 1000 次恰好命中 1000 次”的精确计数。
- 工作集第二组“2 万 id ≈ 16MB”、热集“200 id ≈ 3MB”是估算（行数 × 每行约 800 字节 + 索引页），不是精确字节数；用于说明量级。
- 扫描污染实验中，热集（约 3MB）远小于池（32MB），所以开关时间戳后命中率都回到 1000‰——**本实验未证明“关防护命中率会崩”**，只证明防护机制在计数器层面确实在工作（`not_young` 的差）。要看到命中率层面的差异，需把热集撑到逼近池容量（本机可用更大的 id span 或更小的池复跑）。
- 另一个字段 `ws200000` 那两行是无效实验：`hotread(20000,200000)` 固定读 2 万次、实际只覆盖 id 1..20000，与第二组重复，**正文未引用**。
