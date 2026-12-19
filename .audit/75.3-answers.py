import sys
from pathlib import Path
sys.path.insert(0, ".audit")
from _frg_answers import build
SRC = Path("v2/L4-组件与技术/75-供应链与物流架构/75.3-仓储WMS.md")
ART = Path(".audit/75.3-仓储WMS-首读-2026-12-19.md")
lines = SRC.read_text().splitlines()
def L(snip, why):
    for i, l in enumerate(lines, 1):
        if snip in l: return f"ok · 判据：L{i} {why}"
    raise SystemExit("missing: " + snip)
overrides = {
 "仓储": L("仓储 WMS（Warehouse Management System，仓库管理系统）不是", "一句话给 WMS 的中英文全称与定义"),
 "库位": L("**库位**（bin，也叫货位）是货架上能放货的一个格子", "先把词对齐给库位白话与编码例子"),
 "拣选": L("**拣选**（picking）是按拣选单走到库位把货取出来", "先把词对齐给拣选白话"),
 "ABC": L("**ABC 分类**按拣选频次把 SKU 分成三类", "给 ABC 分类定义与分区规则"),
 "行": L("**行**（order line）是订单里的一条商品记录", "给订单行白话与例子"),
 "错货却藏了": L("## 开篇：周一早班会上，拣货员走了两万步，错货却藏了 15 天", "开篇标题与故事"),
 "列": L("一行是一条记录", "行/列用 Excel 表格比喻解释"),
 "ETA": L("预计到达时间（ETA，estimated time of arrival）", "读前须知给 ETA 全称"),
 "GORM": L("`db.Where(...).Find(...)` 这种 GORM 调用的经验就够", "读前须知说明只需一点 GORM 经验"),
 "重试": L("同一个任务号只扣一次——`pick-001` 第一次返回", "生产版回显与解释说明重试只扣一次"),
 "是干什么": L("## 先把词对齐：WMS 是干什么的，五段作业是什么", "该节比较 ERP 与 WMS 并给五段作业"),
 "ERP": L("ERP（Enterprise Resource Planning，企业资源计划）", "给 ERP 中英文全称与白话"),
 "收货差异超过": L("## 入库：收货差异超过 0.5%，先停下来复核", "入库节给 0.5% 阈值与 996/994 两个例子"),
 "挂起": L("就要挂起复核——拍照、复盘、联系供应商", "说明超阈值挂起复核的操作"),
 "拣货员才少走路": L("## 库位：放得近，拣货员才少走路", "库位节给距离与 ABC 分区"),
 "去重": L("按 SKU 合并去重（同一个 SKU 在本波只保留一行、只拣一次）", "波次节给去重白话"),
 "摘果": L("**摘果**（单订单拣选）", "拣选节给摘果定义"),
 "差别在": L("## 拣选：摘果、播种、分区接力，差别在“走几趟”", "该节对比四种拣选模式"),
 "AGV": L("AGV（Automated Guided Vehicle，自动导引运输车）", "给 AGV 中英文全称"),
 "让差异活得短": L("## 盘点：让差异活得短", "盘点节给差异发现延迟与三策略"),
 "危化": L("危化品（危险化学品）是列入《危险化学品目录》", "特殊品类节给危化品定义与监管要求"),
 "README": L("[tools/examples/75.3-special/README.md](../../../tools/examples/75.3-special/README.md)", "正文链接到示例 README"),
 "temp_zone": L("`temp_zone`（温区）和 ABC 对应的库区范围过滤", "生产版把 temp_zone 中文解释为温区"),
 "MixWith": L("品类的 `MixWith` 列表里有没有对方", "混放矩阵节说明 MixWith 允许清单"),
 "看人效差在哪": L("## 原理版：三种方案跑一遍，看人效差在哪", "原理版节给输入、手算与四行回显"),
 "1/k": L("第 k 热门的商品被选中的概率大约和 `1/k` 成正比", "原理版给 Zipf 概率 1/k 解释"),
 "rand.Float64()*sum": L("再用 `rand.Float64()*sum` 抽一个 0 到总权重之间的随机数", "说明按累积权重抽取随机数"),
 "randBin": L("`randBin` 给每个 SKU 随机分一个库区", "说明 randBin 随机分区"),
 "i%2": L("每个区里用 `i%2` 轮流放到两个库位", "说明 i%2 轮流分库位"),
 "wave=1": L("`wave=1` 就是单订单拣选", "说明 wave 参数为 1 时即单订单拣选"),
 "far": L("取最远的库位距离 `far`", "说明 far 是最远库位距离"),
 "min(a, b)": L("代码里的 `min(a, b)` 是 Go 1.21 起的内置函数", "给 min 内置函数白话"),
 "SELECT": L("`SELECT` 是查行", "生产版说明 SELECT 是查行"),
 "UPDATE": L("`UPDATE` 是改记录", "生产版说明 UPDATE 是改记录"),
 "PostgreSQL 16.16": L("我选 PostgreSQL 16.16 做这份账本", "说明选用版本与镜像摘要"),
 "CHECK": L("并带 `CHECK (qty >= 0)` 约束（数据库在写入时检查条件", "说明 CHECK 是写入时检查条件"),
 "InnoDB": L("MySQL 8.0 的 InnoDB 存储引擎（它支持事务和行锁）", "说明 InnoDB 支持事务与行锁"),
 "sku": L("`sku` 记录 ABC 分类和温区要求", "五张核心表说明 sku 表职责"),
 "CHECK (qty >= 0)": L("CHECK (qty >= 0),   -- 最后一道防线", "建表 SQL 给 CHECK (qty >= 0) 与注释"),
 "task_id": L("`pick_task` 记录拣选任务，`task_id` 是主键", "说明 task_id 是主键与幂等键"),
 "REFERENCES": L("`REFERENCES` 是外键", "说明 REFERENCES 是外键"),
 "NOT": L("`NOT NULL` 表示不能留空", "说明 NOT NULL 不能留空"),
 "SELECT qty ... FOR UPDATE": L("`SELECT qty ... FOR UPDATE`（`SELECT` 是查行）锁行并判断够不够", "说明 FOR UPDATE 行锁"),
 "INSERT": L("`INSERT` 是插入新记录", "说明 INSERT 是插入新记录"),
 "COMMIT": L("`COMMIT`（提交，让事务里的修改正式生效）", "说明 COMMIT 提交"),
 "CONFLICT": L("`ON CONFLICT (task_id) DO NOTHING`", "说明 ON CONFLICT DO NOTHING 是重复任务不扣"),
 "UPDATE stock_naive SET qty = qty - 1": L("`UPDATE stock_naive SET qty = qty - 1`", "第 5 段回显解释并发超卖成 -9"),
 "PRIMARY KEY (task_id)": L("`pick_task` 的 `PRIMARY KEY (task_id)` 加 `ON CONFLICT", "生产做法说明主键加 ON CONFLICT 幂等"),
 "book_qty": L("`book_qty` 账面数", "动碰盘点说明 book_qty 是账面数"),
 "diff": L("`diff` 差异", "动碰盘点说明 diff 是差异"),
 "回滚": L("整个事务回滚（撤销这个事务里已经做过的写入）", "说明事务回滚"),
 "ROLLBACK": L("在 `COMMIT` 前 `ROLLBACK`（回滚，撤销事务里做过的修改）", "说明 dry-run 用 ROLLBACK 不动账本"),
 "bin_id, sku_id": L("按 `bin_id, sku_id` 排序", "边界说明按 bin_id, sku_id 统一加锁顺序防死锁"),
 "削峰": L("对拣选任务做队列削峰（把高峰时段的请求排进队列匀速处理）", "边界给削峰白话"),
}
batches = {
"B1":"标题与一句话：WMS 定义、行走距离与拣选行数决定效率、差异发现延迟决定准确率；20.4→87.0 单/人时，15 天→1 天；新增特殊品类三条规则的结论（35 分钟隔离、229.5 kg 体积重）。",
"B2":"开篇故事：周一早班会 500 单、20.4 单/人时、错货藏 15 天；本节三问与不解决边界（75.1/75.2/75.4/75.5）；读前须知与两层演示。",
"B3":"先把词对齐：ERP 与 WMS 的区别；SKU、库位、库区、ABC 分类、行、批次、效期；ASN、波次、拣选、播种墙、复核、盘点、动碰盘点；三个误区表；五段作业表。",
"B4":"库位节：层级编码与距离模型（0 区 10 m 每区加 25 m、最远往返）；四种库位策略与对比表；ABC 只看拣选频次不看金额的判断。",
"B5":"波次节：8 单合波去重、播种墙；四种聚合维度表（承运商/时效/区域/SKU 重叠度）；波次上限两条判据。",
"B6":"盘点节：差异发现延迟概念；全盘/循环/动碰三种节奏与 5000 库位算账（15 / 9.1 / 1 天）；策略表；成本与时效取舍。",
"B7":"特殊品类节开篇：老陈仓里三类新货的三件事（溶剂与纸箱同区、冷链门开 40 分钟超 35 分钟隔离、沙发按 229.5 kg 体积重结账）；三条规则与 75.7/75.9/75.10 边界；冷链定义与温区。",
"B8":"冷链续：温区是硬件加制度、断链、累计偏离 30 分钟示例、coldExposure 代码与 B1/B2/B3 实测；两条边界（质量部门放行、只按分钟累加）；温区过滤库位与分区接力、冷链代价。",
"B9":"危化品节：危化品定义、资质与 MSDS、GB 50016 分类分区、防爆通风、双人双锁；两条硬规则；混放矩阵 10 组结果与 canMix 代码；边界（不能照抄最小矩阵、无资质拒入）。",
"B10":"大件节：大件定义与地堆重型货架、体积重与计费重公式；四件商品计算；尾板车规则；chargeWeight 代码；边界（除数与合同、入仓量尺寸、地堆位与单独大件波次）；三类对比表与示例链接。",
"B11":"原理版节：输入参数与 Zipf 抽 SKU、累积权重与二分查找；第二步 randBin/abcBin；第三步 run 循环 wave/far/2*far；手算 ① 176.3 秒/20.4 单/人时。",
"B12":"原理版 main.go 代码：skuN/orderN/zones/waveSize 与 walkMPS/pickSec 等常量、randBin/abcBin 生成、uniq/far 计算、四行 run 方案输出。",
"B13":"原理版回显解读：四行结果数字；第 ④ 行只做波次不做 ABC 84.8、ABC 叠波次仅 +2.6%；结论别把 4.3 倍全记在 ABC 头上。",
"B14":"生产版节：为什么需要事务/行锁/幂等/超卖；选 PostgreSQL 16.16 与替代方案 InnoDB/SQLite 对比；五张表结构与 schema 片段；核心函数三步 BEGIN/SELECT FOR UPDATE/INSERT/UPDATE/COMMIT；启动命令。",
"B15":"生产版真实输出与逐段读：上架推荐库位 temp_zone 过滤；失败路径 1 无行锁超卖 -9；失败路径 2 无幂等 pick-001 扣两次 5→3。",
"B16":"生产做法与回滚：FOR UPDATE 排队、PRIMARY KEY(task_id)+ON CONFLICT、CHECK 兜底、20 并发抢 5 件；动碰盘点同事务写 count_task、book_qty/diff；dry-run DRY_RUN=1 ROLLBACK；补偿事务回滚 pick-001；fail-closed；边界死锁/加锁顺序、削峰、task_id 确定性、什么时候别用。",
"B17":"反模式表（9 条）与关联块（前置/并列/下游/专项）以及自检 Q1-Q3（ABC 26% vs 波次 4.3 倍、波次上限、盘点指标）。",
"B18":"自检 Q4-Q6：3C 序列号库位策略、并发扣减 -9 与行锁/唯一键/dry-run、冷链 B2 35 分钟隔离与危化混放矩阵、大件体积重。",
}
extra_t = {
"T+1": L("冷链（cold chain）是商品从入库到出库全程都待在规定温度区间里的安排", "补题 1：小写英文 cold chain——括号给中文定义「全程待在规定温度区间里的安排」"),
"T+2": L("这套链路最怕**断链**——温度有一段时间跑出了规定区间", "补题 2：中文生造词「断链」——给定义与 40 分钟/35 分钟的场景例子"),
"T+3": L("承运商对大件既看实重也看**体积重**——按包装的长 × 宽 × 高（厘米）除以 6000", "补题 3：中文生造词「体积重」——给公式、6000 与沙发 229.5 kg 算例"),
}
c_answers = {
"C1":"删掉三张表（五个误区对照表、五段作业表、三类特殊品类对比表）正文仍通：误区在开篇与各节用数字讲过，五段作业在各节标题与段落里展开，三类品类各用段落讲清了冷链断链/危化混放/大件体积重与代码；反模式表删掉后正文仍有对应解决之道。",
"C2":"仓库要同时管三件事：货放哪（库位按 ABC 和温区放）、单怎么合着拣（波次把 8 单合成一趟，行走 168.8 m 降到 31.0 m/单）、账实差异多快发现（动碰盘点从 15 天压到 1 天）。上线还要靠数据库事务、行锁与任务号唯一键防超卖与重复扣减；特殊品类再加温控累计偏离、混放矩阵和体积重三条规则。",
"C3":"本轮从第 1 段读到第 139 段没有跳读；最费劲的是生产版「逐段读这份输出」那几段：失败路径 1 的 10 并发超卖 -9、失败路径 2 的 pick-001 扣两次，以及 dry-run 与补偿事务回滚，要对着回显逐行核对。",
}
r0 = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
print("filled", build(SRC, ART, overrides, batches, extra_t, c_answers, r0))
