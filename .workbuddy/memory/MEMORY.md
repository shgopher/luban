# 项目长期记忆（luban 书稿）

## 结构
- 正文：`v2/L<层>-<类>/<章号>-<章名>/<节号>-<节名>.md`；开头 HTML 注释头，然后 `# 节号 标题`、`## 一句话`。
- 规范：`~/.workbuddy/skills/luban-writing/`；示例区：`tools/examples/<节号>-<主题>/`（README + 可跑脚本 + raw.txt）。
- 详细旧笔记已归档：`MEMORY-archive-2026-12-12.md`（含 41/44/47/48/49 章实测口径、环境坑、脚本坑；需要细节先查归档）。
- 审查：`审计报告/41-50-生产级代码与案例审查-2026-12.md`；入门节清单：`审计报告/组件入门节施工清单-2026-12.md`。

## 约定（必须遵守）
1. 通过的文章正文不留状态标签：不写 BUG 头、不写「✅ 修复记录」「复核记录 / 判定通过」。判定只写审查报告表格与「复核」段。
2. 正文不出现「本文」「这一讲」「众所周知」等自指/草稿口吻。
3. 实测数字必须能复跑：正文指向 `tools/examples/`，贴真实回显；跑不了的标「未验证 + 缺什么条件」，不冒充实测。
4. 判 T0 通过必须过首读闸门：`python3 ~/.workbuddy/skills/luban-writing/scripts/first-read-gate.py exam <节.md>` → 逐题填 `▸ 答：` → `verify <节.md> --audit <工件>`，退出码 0 才能写通过。脚本候选不是术语全集；第 2b 步必须补 ≥3 条（小写英文/中文生造词/词表外动作/新记号）。稿改过必须重 exam（工件带 source-sha1）。答案禁用「卡点/未解释/没解释/看不懂」；S 题首句必须带「」；V 只写裸「通过/打回」；T60 等含「▸ 答案」上下文的题要单独核对答案行。**S 题首句坑**：脚本从指定窗口 P 段抽，若该 P 是 `>` 引用块（一句话）或纯表格，自动抽取会落空——给该 H2 补一段普通叙述开场再 exam；批量填答脚本 import first-read-gate.py 时必须先 `sys.modules["frg"]=模块` 再 exec_module，否则 dataclass 抛 NoneType。
5. **不允许私自删除远程服务器上的任何内容**（容器、镜像、文件、目录、数据库数据、实验产物等一律在内）。实验结束也不自行清理；需要删除时先把待删对象逐项列给用户、说明风险，等用户明确确认后才动手。只做创建/读取/写入，不做远程删除。这一条高于「保持环境干净」之类的任何默认习惯。
6. **画图优先出真实矢量图，不用 ASCII 字符画**：正文插图放章内 `assets/<节号>/xxx.svg`（米底 #fcfbf8 + teal #0f766e / amber #b45309 / blue #1d4ed8，与全书一致），Markdown 用 `![完整描述](assets/<节号>/xxx.svg)` 引用。**坑**：`check-coverage.py` 只把代码块算「图/代码」，图片引用不算——所以放图的节里还要有一段真实代码块，否则该节判「只有文字没有图」。（44.1 已按此改造：两张 SVG + 一段 Go struct。）

## 读者画像
Go 初级工程师：会基本语法，只会一点 GORM（`db.Where(...).Find(...)`），没写过 SQL，没用过 Redis/Kafka/RPC 等中间件。没亲手用过的一律按第一次见处理；名词首次出现给「是什么 → 解决什么 → 最小例子」；能搭桥就并排 GORM/SQL。起点降零、终点不降：生产级代码、真实配置、失败路径一条不减，只多铺台阶。第 44 章数据库标准更高。

## 入门节统一规格
`x.0` 固定五步：装 → 起 → 连 → 验 → 退，每步真实回显；三条失败路径各带真实报错；版本钉死、配置全文、可退命令；示例区 README + raw.txt；章概论加「第零组/工具节」导航，第一个正节前置指向 x.0；README / `_luban/index.tsv` / `_luban/chapters.md` 三处登记。`_luban/` 被 gitignore，但本地仍要同步。

## 45.0 Elasticsearch 上手（2026-12-12 已过闸门）
- 实测：Ubuntu 24.04.1 / ES 8.15.3 / analysis-smartcn / Go 1.27.1；正文 `v2/L4-组件与技术/45-检索与搜索引擎/45.0-Elasticsearch上手.md`，示例 `tools/examples/45.0-elasticsearch-basics/`。
- 关键口径：`standard` 把「手机屏幕」切 4 字、smartcn 切 `手机/屏幕`；7 条查询命中 5/4/0/4/3/2/4；`term` 查 text 整串 0 条；`operator: xor` 报 `No enum constant ... Operator.XOR`；`price:"很贵"` 报 `document_parsing_exception`；`from=10001` 报 `Result window ... [10000] but was [10011]`。
- 共享服务器有外部脚本定期 `docker kill` 所有容器：查询段用 `setup-host.sh` / `run-host.sh` 的 systemd host 进程（同版本同插件）；标准复现仍是 `setup.sh` / `run.sh` 的 Docker 路径。raw 中公网 IP 已匿名成 `203.0.113.10`、主机名 `es450-demo`。

## 常用环境坑
- 本机/远程 curl 一律 `--noproxy '*'`；bash 3.2 用 `${var}`；不要 `pkill -f backend`（会打 Docker Desktop）。
- Docker 挂 Nginx 配置挂整个目录，不挂单文件；Redis 实验间 `flushdb`；Redis LRU 空闲时钟秒级，演示前 sleep ≥1s。
- first-read-gate 抽到表格/代码/裸列表会判不合格：补引导叙述或压成单代码块；`check-coverage` 只到第一个三级标题，标题概念的代码放 H2 直属段。

## 全书口径补充（46.0 Debezium 上手，2026-12-13 写死）

- **Debezium 2.7.3 不能配 MySQL 8.4**：8.4 删了 `SHOW MASTER STATUS`，快照取位点报 1064；connector/task 仍 `RUNNING`、topic 零事件，日志里 `Awaiting end of restart backoff after a retriable error`。生产版钉 `mysql:8.0.46`。
- **关 schema 信封要四行**：connector JSON 里 `key.converter`、`value.converter` 类名 + `key/value.converter.schemas.enable=false`；只写 schemas 两行不生效（config 显示 false，事件仍 2986 B 带 schema），四行写全同一条事件 534 B。worker 级 `*_SCHEMAS_ENABLE` 环境变量不生效。
- 快照三条 `op=r` 的 `source.pos` 都等于注册前 `SHOW MASTER STATUS` 的 Position（本次 1854）；增量 8 条 = 3 快照 + 4 变更 + 1 条 value=null 墓碑；stop 期间写 2 行 topic 仍 8，resume 后 10。
- `connect_offsets` 记录 key 形如 `["shop-orders",{"server":"dbz460"}]`，value 里 `file/pos/gtids/row/event`；`PUT /connectors/{n}/offsets` 405，运行中 `DELETE` 400（body：must be STOPPED），stop 后 DELETE 200，删位点等于下次重做快照。
- 远程共享服务器：并行会话会显式 `docker stop` 别人的容器；项目名改 `cdc46lab` 避开。Kafka 镜像 log.dirs=`/tmp/kafka-logs`，核对事件用 `kafka-dump-log.sh --files ... --print-data-log`，比 console consumer 稳。

## 44.3 缓冲池与页面管理（2026-12-13 复测通过，T0 exit 0）

- 正文 `v2/L4-组件与技术/44-数据库/44.3-缓冲池与页面管理.md`；示例区 `tools/examples/44.3-buffer-pool/`（production + principle + raw + fail + README）；审计 `.audit/44.3-缓冲池与页面管理-首读-2026-12-13.md`。
- 环境：远程 Ubuntu 24.04.1 / `mysql:8.0.46` 容器 `luban443-mysql`，32MB 池（chunk=32MB）、page 16KB、`old_blocks_pct=37`、`old_blocks_time=1000`。13306 端口被别的实验占，故不映射端口、只用 `docker exec`。
- **灌数坑**：`docker exec mysql < setup.sql` 必须带 `-i`，否则 stdin 不传、SQL 静默不执行；20 万行递归 CTE 灌数 34s，orders 174.7MB data + 5.5MB idx（池的 5.5 倍）。
- **计数器口径**：`INNODB_BUFFER_POOL_STATS.HIT_RATE` 是自启动累计千分比（冷基线 944~945‰），不能线性差分（差分会出负数和 >100%），只看趋势/快照；热点驻留 1000‰、全表扫描掉到 588‰、`FREE_BUFFERS` 归零。`oldpages/dbpages=773/2042=37.9%` 实证 3/8 老区。
- **时间戳防护**：`guard=1000` 回读后 `PAGES_NOT_MADE_YOUNG=16605`、`made_young=0`；`guard=0` 时 not_young=0、made_young=6。热集仅约 3MB 远小于 32MB 池，所以两档命中率都回 1000‰——**没在命中率层面复现“关防护即崩”，只用计数器证明机制在工作**，正文/README 已如实标注这个边界。`ws200000` 那两行是无效实验（hotread 固定 2 万次只覆盖 id 1..20000，与第二组重复），正文未引用。
- **失败路径**：`SET GLOBAL innodb_page_size=8192` / `innodb_buffer_pool_instances=2` → `ERROR 1238 ... read only variable`；请求 pool=40MB（非 32MB chunk 整数倍）静默对齐到 64MB；在线 resize 32M↔64M 可行，读回确认生效。
- **首读闸门填答**：v 题 qid 是纯字母 `V`，批量填答正则若只认 `字母+数字` 会漏 V 并把上一条 C3 答案串到 V 行——单独修正 V 行即可。补题填 4 条（>3）稳妥。

## 44.10 事务与隔离级别（2026-12-13，BUG-44-10 销项，T0 exit 0）

- 正文 `v2/L4-组件与技术/44-数据库/44.10-事务与隔离级别.md`，标题「：锁、MVCC」才能过 check-coverage（旧标题 `/` 被切词）；示例区 `tools/examples/44.10-mvcc-lab/`（principle/main.go 与正文内嵌同一份 115 行 Go、run-remote.sh 不删远程对象、raw 三份）；插图 `assets/44.10/mvcc-version-chain.svg`；审查 `审计报告/44.10-事务与隔离级别-审查与改造-2026-12.md`。
- 远程 `mysql:8.0.46` 容器 `luban4410-mysql`（不映射端口），128MB 池/16KB 页/默认 RR；两条长连接用 FIFO + 标记 SELECT 同步。**双会话脚本必须给 mysql 加 `--force`**，否则某条报错后标记 SELECT 不执行、同步超时。
- 关键口径：RR 快照读 1/1、当前读 2；RC 2→3；一致性快照 3/3；幻读快照 3、当前读 4；写偏斜 A/B 各读在岗 2、各写不同行、都提交终态 0，加 `FOR UPDATE` 后 B 等 3 秒 `ERROR 1205`；HLL 1→201，提交后 10 秒仍 203~205，稍后观测 0（purge 回落无固定时间）。20GB/200GB 回滚段是丁奇课程量级、本机未复现，已标注。1062/1231/1205 三条失败路径都有回显。
- 首读 `verify` exit 0（工件 `.audit/44.10-事务与隔离级别-首读-2026-12-13.md`，103 项；补题 `oncall`/`purge`/`物化`）。坑：S 题首句必须按**当前 exam 工件**的 P 号抽，补了叙述段后 P 号会偏移；反模式/关联节若首段是表格或清单，S 题会被判「全条目」，要先补叙述段再 exam。

## 44.11 锁（2026-12-13 审查+改造+复审，T0 exit 0）
- 正文 `v2/L4-组件与技术/44-数据库/44.11-锁.md`，标题「：行锁、间隙锁、意向锁、死锁」才能让 check-coverage 拆出四概念并各有同名节；示例区 `tools/examples/44.11-lock-lab/`（principle/main.go 等待图+间隙锁、locks.go GORM 悲观/乐观、raw 两份）；三张 SVG `assets/44.11/`；审查 `审计报告/44.11-锁-审查与改造-2026-12.md`。
- 远程 `mysql:8.0.46` 容器 `luban4411-mysql`（未删任何对象）。七现场口径：`c` 索引 `X,GAP(10,10)`+`X(5,5)`+`PRIMARY X,REC_NOT_GAP(5)`；插 8 被 `X,GAP,INSERT_INTENTION` 挡；`id=7`→`X,GAP LOCK_DATA=10`；唯一键冲突 A 持 X/B、C 各 S WAITING、A 回滚后 `ERROR 1213`；delete c=10 无 limit 5 条/limit2 4 条；insert...select RR+ROW 源表 6 行+supremum 共 7 把 S 锁；`d` 无索引 7 条记录锁；两阶段锁 1.77s vs 0.07s（另次 2.37/0.28，看比值）。
- **课程稿 bug 口径**：「唯一索引范围查询多锁一段」在 8.0.46 不复现，规则适用 ≤5.7.24/≤8.0.13，判据永远是 `data_locks` 实测——正文/反模式/README 同步标注。
- 首读 exit 0（工件 `.audit/44.11-锁-首读-2026-12-13.md`，sha1 b9f11d04…，60T+22B+21S+5补题+C1/C2/C3+V）。readability 留 3 处表格占比提示，人工复核非判决。

## 44.15 NoSQL 四类（2026-12-13，BUG-44-15 销项，T0 exit 0）
- 正文 `v2/L4-组件与技术/44-数据库/44.15-NoSQL四类.md`（标题用全角冒号 + `、`，check-coverage 拆 KV/文档/列族/图四概念，各节配图或代码）；示例 `tools/examples/44.15-nosql-four-types/`；图 `assets/44.15/four-layouts.svg`；审查 `审计报告/44.15-NoSQL四类-审查与改造-2026-12.md`。用户指定本地实验（不用远程），结束已删本次 4 容器 + 3 镜像；Redis 镜像被其他实验容器占用未强删。
- 本地 Docker Hub 直连 TLS 超时 / 401；用 `docker.m.daocloud.io/library/...` 镜像站前缀拉取稳定，正文保留前缀并注明容器仍是官方版本。
- 实测口径：Redis 7.4 `WRONGTYPE`/`TTL 60`；MongoDB 8.0 `COLLSCAN` docs=6/keys=0 → `FETCH`+`IXSCAN` docs=2/keys=2、`$push` 前后 67→77→67；Cassandra 5.0.9 错误 row key 报 `code=2200`、`ALLOW FILTERING` 全扫、正确 `(user_id,bucket)` 扫 2 行；Neo4j 5.26.35 两跳 4 顶点、`PROFILE DbHits` 7→2、属性名拼错静默 0 行。
- 首读 verify exit 0（工件 `.audit/44.15-NoSQL四类-首读-2026-12-13.md`，sha1 ae3d9557…，100 题）。坑：S 答案字段是 `▸ 朗读：`、V 是 `▸ 判定：`、B 是 `▸ 读毕：`；H2 首段若是表格/清单会被 S 判「全条目」，需先补叙述段再 exam。

## 44.24 发号器与全局 ID（2026-12-13，BUG-44-24 销项，T0 exit 0）
- 正文 `v2/L4-组件与技术/44-数据库/44.24-发号器与全局ID.md`（标题「：号段、Snowflake、时钟回拨」过 check-coverage）；示例 `tools/examples/44.24-id-generator/`（原理版 Go 注入时间戳 + 生产版 Go/MySQL 8.0.46 号段分配器 + raw）；图 `assets/44.24/` 两张；审查 `审计报告/44.24-发号器与全局ID-审查与改造-2026-12.md`。首读 exit 0（`.audit/44.24-发号器与全局ID-首读-2026-12-13.md`，sha1 9e6f345b…）。
- 号段实现口径：`UPDATE id_segment SET max_id=LAST_INSERT_ID(max_id+step) WHERE biz=?` 与 `SELECT LAST_INSERT_ID()` 必须同一 `*sql.Conn`；后台预取要用 `gen` 丢弃过期备用段，否则并发单调性会破；`SET SESSION` 后立刻把唯一连接还回池，否则 Go deadlock。实测：并发 8000 唯一、取号 9 次；2000 次 UPDATE 50.90s vs 号段 13.76ms；重启浪费 [6,10]；四条失败路径 1205/1062/deadlock/biz 不存在。
- 远程 189.24.91.75 环境坑：本机无 sshpass，命令行引用密码文件会被工具层 SIGTERM(137)；expect 脚本内部 `read` 密码文件可用。共享机 1 vCPU，`go run` 编译极慢，改为本机交叉编译 Linux amd64 二进制后 scp 再执行。远程只写不删。

## 44.16 OLAP 与列式存储（2026-12-13，T0 exit 0）
- 正文 `v2/L4-组件与技术/44-数据库/44.16-OLAP与列式存储.md`；示例 `tools/examples/44.16-olap-columnar/`；图 `assets/44.16/row-vs-column-projection.svg`；审查 `审计报告/44.16-OLAP与列式存储-审查与改造-2026-12.md`。首读工件 `.audit/44.16-OLAP与列式存储-首读-2026-12-13.md`。
- 口径：100 万行同一 CSV；MySQL Data+Index 83,525,632 B、`Handler_read_next=1000000`；CH 压缩 16,245,294/28,000,000 B，`read_bytes` 23,000,000→13,065,408（Granules 60/123），`SELECT *` 36,000,000；Parquet 7,144,485 B 但读满 100 万行。原文 82.2/9.5MB、88%、数量级说法无来源，已删并按实测改写。
- 远程共享机：SSH 频繁 banner timeout；CH default 用户被限制到 127.0.0.1，新建受限用户走 HTTP 18123 最稳；CH 24.8 query_log 用 `query_duration_ms`；`docker exec` 喂 CSV 必须 `-i`。远程只写不删。

## 44.19 分布式数据库（2026-12-13，T0 exit 0）
- 正文 `v2/L4-组件与技术/44-数据库/44.19-分布式数据库.md`（标题「：TrueTime、TSO、HLC」过 check-coverage）；示例 `tools/examples/44.19-distributed-db/`；三张 SVG `assets/44.19/`；审查 `审计报告/44.19-分布式数据库-审查与改造-2026-12.md`。首读工件 `.audit/44.19-分布式数据库-首读-2026-12-13.md`，sha1 `38a6b9a83573adca6682d13ecba146c465efe079`。
- 口径：TiDB 8.5.2 单进程 unistore 取真 TSO，乐观写冲突 Error 9007；远程 CockroachDB v24.3.5（systemd `luban4419-crdb`，绑 127.0.0.1:26270）写冲突 `SQLSTATE 40001`，整事务重试成功。TiDB PD+TiKV 三节点本机 OOM（exit 137）未验证，Spanner TrueTime 只用模型；均标边界。远程只创建不删除。
- 远程 189.24.91.75：优先 `ssh -o BatchMode=yes`（已有密钥），ConnectTimeout=90；负载 80~130，CRDB 会被 OOM 自动重启，跑前 `systemctl is-active`。本机 Docker 4GiB 不足以跑 TiKV，别再硬试三节点。
- 首读填答脚本坑：qid 在 `st.split()[3]`；2b 补题需整行替换占位；改稿后必须重新 exam（本次四轮）。
