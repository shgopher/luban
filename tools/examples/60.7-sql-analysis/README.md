# 60.7-sql-analysis：从 SQL 到分析（关联规则原理版与 MySQL + Python 生产版）

对应节：[60.7 从 SQL 到分析：五种姿势、关联规则](../../../v2/L4-组件与技术/60-数据平台与数仓/60.7-SQL分析.md)。

两件交付物都在：原理版用 5 笔订单、58 行 Go 把支持度、置信度、Apriori 逐层剪枝算一遍；生产版用 MySQL 8.4.3 + Python 3.12（pandas 3.1.2 / SQLAlchemy 2.1.10 / PyMySQL 1.2.4 / efficient_apriori 2.0.6）跑真实面包店 21,293 行明细，复现课程里的 `19 / 14 / 8`。

## 跑法

**验证环境**：远程 Ubuntu 24.04.1 LTS + Docker 29.10.2（用户提供）。镜像：`golang:1.27.1-bookworm`（Go 1.27.1）、`mysql:8.4.3`（`mysql@sha256:106d5197fd8e4892980469ad42eb20f7a336bd81509aae4ee175d852f5cc4565`）、`python:3.12-slim`（`python@sha256:5b5fe805d367f8f5a359ded6ab2652b7f9a206453ee6ee789c0045ba6ec15016`）。

### 原理版（不依赖网络，`--network none`）

```bash
cd principle
docker run --rm --name luban607-go --network none \
  -v "$PWD":/work -w /work golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && GO111MODULE=off go run main.go'
```

### 生产版

数据集：公开 GitHub 镜像 `https://raw.githubusercontent.com/viktree/curly-octo-chainsaw/master/BreadBasket_DMS.csv`，保存为 `prod/bread_basket.csv`（21,293 行商品明细，CRLF 换行，约 694 KB）。

```bash
cd prod
docker network create luban607-net
docker run -d --name luban607-mysql --network luban607-net --memory 600m \
  -e MYSQL_ROOT_PASSWORD=pass -e MYSQL_DATABASE=wucai \
  -p 127.0.0.1:13306:3306 mysql:8.4.3 --local-infile=1

# 等 MySQL 就绪（mysqladmin ping 返回 alive）后：
docker cp bread_basket.csv luban607-mysql:/tmp/bread_basket.csv
docker exec -i luban607-mysql mysql -uroot -ppass wucai < schema.sql
docker exec -i luban607-mysql mysql --local-infile=1 -uroot -ppass wucai < load.sql
docker exec -i luban607-mysql mysql -uroot -ppass wucai < stats.sql

docker run -d --name luban607-py --network luban607-net --memory 400m \
  -v "$PWD":/work -w /work python:3.12-slim sleep infinity
docker exec luban607-py pip install pandas sqlalchemy pymysql efficient_apriori
docker exec luban607-py python /work/analyze.py

# 失败路径复现
docker exec -i luban607-mysql mysql --local-infile=1 -uroot -ppass wucai < fail_crlf.sql
docker exec -i luban607-mysql mysql -uroot -ppass wucai < fail_groupconcat.sql
docker exec luban607-py python /work/failures.py
```

## 真实输出（原始回显见 `raw/`）

```text
# 原理版 raw/00-principle-remote.txt
go version go1.27.1 linux/amd64
gofmt_begin
gofmt_end
订单数=5, min_support=0.40
support(牛奶) = 4/5 = 0.80
support(面包) = 3/5 = 0.60
support(啤酒) = 3/5 = 0.60
频繁 1 项集: [牛奶 面包 啤酒]
support(牛奶,面包) = 3/5 = 0.60  保留
support(牛奶,啤酒) = 2/5 = 0.40  保留
support(面包,啤酒) = 1/5 = 0.20  剪掉
3 项候选: 0 个（面包,啤酒 0.20 被剪，含它的超集不再生成）
confidence(牛奶→啤酒) = 0.40/0.80 = 0.50
confidence(啤酒→牛奶) = 0.40/0.60 = 0.67

# 生产版 raw/02-stats-remote.txt
rows_total	orders	none_rows	distinct_items
21293	9531	786	95
duplicate_extra_rows	orders_with_duplicates
1653	1437
missing_ids
153

# 生产版 raw/03-analyze-remote.txt
raw_rows=21293 raw_orders=9531
clean_rows=20507 clean_orders=9465
transactions=9465
min_support=0.02 min_confidence=0.5
itemsets_1=19 itemsets_2=14 rules=8
rule1: ('cake',) -> ('coffee',) support=0.0547 confidence=0.5270 lift=1.10
rule2: ('cookies',) -> ('coffee',) support=0.0282 confidence=0.5184 lift=1.08
rule3: ('hot chocolate',) -> ('coffee',) support=0.0296 confidence=0.5072 lift=1.06
rule4: ('juice',) -> ('coffee',) support=0.0206 confidence=0.5342 lift=1.12
rule5: ('medialuna',) -> ('coffee',) support=0.0352 confidence=0.5692 lift=1.19
```

## 失败路径

```text
# A CRLF 用 '\n' 导入：Item 末尾残留 \r raw/04-fail-crlf-remote.txt
rows_total	none_exact
21293	0
hex_item	item_len
42726561640D	6
5363616E64696E617669616E0D	13

# B GROUP_CONCAT 截断 raw/05-fail-groupconcat-remote.txt
Transaction	items
3	cookies,hot chocolat
Level	Code	Message
Warning	1260	Row 2 was cut by GROUP_CONCAT()

# C 不过滤 NONE raw/06-failures-py-remote.txt
A no-set result: itemsets_1=19 itemsets_2=14 rules=8
B with-none: itemsets_1=20 itemsets_2=16 rules=9 none_rules=1
  rule: {none} -> {coffee} (conf: 0.533, supp: 0.042, lift: 1.121, conv: 1.123)

# 行口径 vs 订单口径 raw/07-clean-stats-remote.txt
coffee rows=5471 orders=4528（25.7% vs 47.8%）
```

## 清理

```text
== before ==
luban607-py python:3.12-slim
luban607-mysql mysql:8.4.3
removed python:3.12-slim
== after ==
containers_named_luban607=0
network_luban607=0
image_python_slim=0
remote_dir=removed
== existing containers untouched (count) ==
10
```

## 浮动说明

- 原理版的 5 笔订单、3 种商品、`min_support=0.40` 是**教学样例**，只为让手算、代码、输出三处对齐；换成真实数据会得到不同结果。
- 生产版的 `bread_basket.csv` 来自公开 GitHub 镜像，未与 Kaggle 原始下载逐字节比对；21,293 是**行数**（商品明细），9,531 是**订单数**（过滤 `NONE` 后 9,465 笔），课程资料里「21,293 笔订单」的说法按实测口径更正为「21,293 行明细」。
- `itemsets_1=19 itemsets_2=14 rules=8` 只对这份数据 + `min_support=0.02` + `min_confidence=0.5` 成立；换数据或换阈值都要重算。
- 本次验证在远程服务器上只创建了 `luban607-*` 容器/网络与 `/root/luban607-verify`，完成后全部删除并核对残留 0；服务器上其他任务已有的 10 个容器未触碰。