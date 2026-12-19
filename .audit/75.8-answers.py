import sys
from pathlib import Path
sys.path.insert(0, ".audit")
from _frg_answers import build
SRC = Path("v2/L4-组件与技术/75-供应链与物流架构/75.8-仓网规划与分仓选址.md")
ART = Path(".audit/75.8-仓网规划与分仓选址-首读-2026-12-19.md")
lines = SRC.read_text().splitlines()
def L(snip, why):
    for i, l in enumerate(lines, 1):
        if snip in l: return f"ok · 判据：L{i} {why}"
    raise SystemExit("missing: " + snip)
overrides = {
 "分仓规则": L("## 分仓规则：一个城市只分给一个仓", "该 H2 节起解释唯一归属、主键兜底、场景过滤与切换回退"),
 "仓容约束": L("## 仓容约束：超容的方案直接不可行", "该节解释仓容硬约束、SQL 汇总负载与 capacity_wan 比较、两个易漏口子"),
 "库存分布与铺货": L("## 库存分布与铺货：按覆盖单量备，不是每仓全量", "该节用 cover 61000 件/488 万 vs full 122000 件/976 万讲铺货"),
 "evaluate_scenario": L("`evaluate_scenario` 评估函数", "L15 一句话点出评估函数；L256 起详述其步骤与职责"),
 "rollback_scenario": L("`rollback_scenario('S2')` 一句话切回 S2", "L258 说明回切场景保留规则与指标；L192 schema 给出函数定义"),
 "加了一个仓": L("## 开篇：加了一个仓，库存翻了一倍", "L17 开篇标题与 L19-25 的故事解释了加仓后库存翻倍"),
 "库存翻了一倍": L("## 开篇：加了一个仓，库存翻了一倍", "L19-25 开篇故事说明两仓全量铺货使库存 488 万→976 万"),
 "SKU": L("全量 SKU（库存单元", "L23 首次出现 SKU 时给了白话定义：库存单元，一个具体规格的商品"),
 "struct": L("`struct`、切片", "L29 说明读前只需 Go 基本语法，struct 属其中；L37 用 struct 声明 City/Warehouse"),
 "map": L("`struct`、切片、`map`", "L29 列出 map 为基本语法；L43 说明距离矩阵 dist 用 map 组织"),
 "先对齐几个词": L("## 先对齐几个词", "L31 起八个词条每个给定义、最小例子和不是什么"),
 "FDC": L("FDC（Forward Distribution Center，前置仓）", "L35 给出 FDC 中英文全称与「离消费者近、只备畅销品」的解释"),
 "限流": L("大促限流（单量太大时限制进入的订单量）", "L39 给出限流的白话解释并说明它属订单路由的动态改派"),
 "full": L("每仓铺全量（`full`）", "L45 说明 full 是每个仓各备全量，与 cover 对照"),
 "常见误区": L("## 五个常见误区", "L51 起列五句误区并给对照表"),
 "(scenario_id, city)": L("主键 `(scenario_id, city)`", "L70 对照表点明主键保证唯一归属；L108 说明重复插入被拦"),
 "city": L("`city`、`warehouse`、`distance` 三张表", "L79 说明三张地基表；L240 列出各表职责"),
 "distance": L("`city`、`warehouse`、`distance` 三张表", "L79 说明 distance 是仓到城市的公里数矩阵"),
 "城市只分给一个仓": L("## 分仓规则：一个城市只分给一个仓", "该节讲为什么必须唯一归属与数据库如何兜底"),
 "scenario_assign": L("生产版 `scenario_assign` 表的主键", "L108 说明其主键 `(scenario_id, city)` 与 unique_violation 拦截原文"),
 "ns": L("unique_violation", "T21 的记号切自 violation；L108 给出该约束的拦截原文与含义"),
 "key": L("主键", "L108 说明主键（primary key）保证一个城市只有一条归属记录"),
 "scenario_wh": L("用 `scenario_wh` 过滤候选仓", "L110 说明场景勾选的候选仓表；L240 列出表职责"),
 "LATERAL": L("`LATERAL` 子查询（SQL 里能在子查询中引用左边那一行数据的写法", "L110 给出 LATERAL 白话定义与用途"),
 "WHERE": L("WHERE status = 'active'", "L253 解释部分唯一索引只对 status='active' 的行建约束"),
 "warehouse.capacity_wan": L("capacity_wan", "L136 说明负载和 capacity_wan 比较判超容"),
 "string_agg": L("string_agg", "L136 说明 string_agg 拼出「上海仓 需 12.2 万 > 仓容 12.0 万」写进 note"),
 "feasible": L("`feasible` 置 `false`", "L136 与 L138 说明超容时 feasible=false 且 activate 被拦"),
 "v_bad = 0": L("`v_bad = 0`", "L150 说明 v_bad=0 直接当 feasible 写进指标表"),
 "v_note": L("`v_note`", "L150 说明 v_note 把哪个仓超了多少写清楚"),
 "仓租": L("仓租（固定，每个仓 25 万元/月）", "L43 给仓租定义；L154 起选址成本模型详述四笔钱"),
 "末端": L("末端配送（从发货仓到消费者", "L43 给末端配送定义；L154 节标题与四笔钱公式"),
 "持有四笔钱": L("## 选址成本模型：仓租、干线、末端、持有四笔钱", "该节解释四笔钱如何加总并给出 3 仓 vs 2 仓对比"),
 "evaluate": L("`evaluate` 里四行累加", "L162 说明成本四行累加代码来自原理版 evaluate"),
 "不是每仓全量": L("## 库存分布与铺货：按覆盖单量备，不是每仓全量", "该节讲按覆盖单量铺货与每仓全量的库存差一倍"),
 "allocate_stock(p_scenario, p_mode)": L("`allocate_stock(p_scenario, p_mode)`", "L187 说明函数两个分支 cover/full 并给 SQL 代码"),
 "cover|2|61000|488.0|15.0|9.76": L("cover|2|61000|488.0|15.0|9.76", "L209 引生产版回显第 7 段 cover 汇总原文"),
 "scenario_stock": L("`scenario_stock` 只是计划量", "L211 说明 scenario_stock 是计划量，库存扣减入库归 75.3/75.6"),
 "枚举": L("## 原理版：枚举 14 个方案", "L213 起原理版枚举 C(4,1)+C(4,2)+C(4,3)=14 个方案并给代码"),
 "选总成本最低": L("## 原理版：枚举 14 个方案，选总成本最低", "L213 节讲可行方案按总成本最低取优"),
 "场景表": L("## 生产版：PostgreSQL 16 的场景表、评估函数与唯一生效", "L238 起生产版讲八张表、评估函数与唯一生效"),
 "scenario": L("`scenario`（场景及状态", "L240 列出 scenario 表与状态 draft/active/retired"),
 "active": L("`draft`/`active`/`retired`", "L240 说明三种状态含义；L253 说明 active 唯一"),
 "retired": L("`draft`/`active`/`retired`", "L240 说明 retired 是旧场景保留状态，可回切"),
 "scenario_one_active": L("`scenario_one_active` 是一个部分唯一索引", "L253 解释部分唯一索引只对 active 行生效"),
 "evaluate_scenario(p_scenario)": L("`evaluate_scenario(p_scenario)`：校验场景存在", "L256 详述评估函数步骤，L258 给对生效场景调评估被拦原文"),
 "被拦截: 场景 S2 正在生效，改规则请新建草稿场景": L("被拦截: 场景 S2 正在生效，改规则请新建草稿场景", "L256 引生产版第 6 段拦截原文并解释只对草稿生效"),
 "S1|draft、S2|active": L("`S1|draft、S2|active`", "L258 说明 S2 生效后的状态回显与切换逻辑"),
 "被拦截: 场景 S5 还没评估，不能生效": L("被拦截: 场景 S5 还没评估，不能生效", "L258 说明空草稿直接启用被三关校验拦下"),
 "SELECT ... FOR UPDATE": L("`SELECT ... FOR UPDATE`", "L260 边界一：并发评估互相覆盖，要行锁或队列串行"),
 "BEGIN ... COMMIT": L("`BEGIN ... COMMIT`", "L260 边界二：两条 UPDATE 要包在一个事务里防空窗"),
 "FOR": L("`SELECT ... FOR UPDATE`", "L260 用 FOR UPDATE 行锁串行化并发评估"),
 "UPDATE": L("两条 `UPDATE` 要包在一个事务里", "L260 说明旧 active→retired、新→active 两条 UPDATE 需同事务"),
 "COMMIT": L("`BEGIN ... COMMIT`", "L260 说明用 BEGIN/COMMIT 包住切换的两条 UPDATE"),
 "事务": L("两条 `UPDATE` 要包在一个事务里", "L260 给出事务白话：要么全成要么全不成，防没有 active 的空窗"),
 "快照": L("`scenario_metric` 是「评估时刻」的快照", "L260 说明指标是评估时刻快照，城市单量变了不会自动更新"),
 "重建": L("要手工重建旧规则", "L274 反模式表说明一删了之的后果是手工重建，解决之道是 retired 保留"),
 "去重": "ok · 判据：L23 用「上海重复算了一遍」讲了重复计数，L108 用主键保证一个城市只留一条归属（去重）",
 "evaluate_scenario('S1')": L("`evaluate_scenario('S1')` 返回 `feasible=f`", "L292 Q1 引 evaluate_scenario('S1') 返回可行标志为 f"),
 "activate_scenario('S1')": L("`activate_scenario('S1')` 被拦", "L292 Q1 引 activate_scenario('S1') 被拦原文"),
}
batches = {
"B1":"开篇故事：上海单仓 69.7% 次日达且超容（12.2>12），加成都仓后两仓全量铺货库存 488→976 万、草稿分仓写两行多算 4.0 万单，顾问算出 3 仓 223.80 万反比 2 仓 239.00 万便宜 15.20 万；边界：路由归 75.2、库位归 75.3、干线归 75.4；读前须知。",
"B2":"先对齐几个词：仓网与仓网结构、服务范围与覆盖半径、分仓规则、仓容、选址成本模型、库存分布与铺货、枚举选址与重心法、次日达覆盖率算法。",
"B3":"五个常见误区逐句拆开：单仓最省钱、草稿可写两行、距离最近不看仓容、按省份估覆盖率、每仓铺全量，并开始给误区对照表。",
"B4":"误区对照表收尾；进入仓网结构与服务范围：一个大仓打天下的时效与仓容代价，三张地基表（city/warehouse/distance）、原理版评估核心代码与平手/分母/例外三个细节。",
"B5":"分仓规则节：重复分仓反例 16.2 vs 12.2、主键 scenario_assign 兜底、scenario_wh 过滤候选仓与 LATERAL 子查询 SQL、行数校验，以及场景整体切换与回退思路。",
"B6":"仓容约束节：4 个单仓全超容、2 仓 4 个方案被拦；evaluate_scenario 的超容 SQL 与 feasible/note 用法；两个易漏口子（抛货体积仓容、爬坡期不改进设计仓容）。",
"B7":"选址成本模型节：四笔钱的公式与 benchmark，14 方案最便宜是 3 仓 223.80 万，对比 2 仓 239.00 万净省 15.20 万的来路，四笔钱的 Go 常量代码与单位统一，为什么干线翻盘，成本模型三条边界。",
"B8":"库存分布与铺货节：备 15 天日均 32.53 万元/天，cover 61000 件/488 万/15 天 vs full 122000 件/976 万/30 天的算法，allocate_stock 两个分支 SQL 与回显原文，铺货不是越少越好与边界。",
"B9":"原理版节：combos 枚举 14 方案取最优代码，逐行读三行结果（选 1 仓无可行、选 2 仓上海+成都 239.00/79.5%、选 3 仓上海+武汉+成都 223.80/91.8%）与四个反例数字，枚举法的适用边界。",
"B10":"生产版节前半：八张表职责；两条约束 scenario_one_active 部分唯一索引与 scenario_assign 主键的 SQL；evaluate_scenario 校验/分仓/算指标/仓容步骤与对 S2 调评估被拦原文。",
"B11":"生产版后半：activate_scenario 三关校验（S1 被拦、S5 被拦、S2→S3 状态迁移），rollback_scenario 回切 S2 保留规则指标；三条边界（并发重算要锁/切换要事务/指标是快照）；反模式表前四条。",
"B12":"反模式表后四条（生效场景可改、无回退、空草稿启用）与关联块四行（前置 75.1/75.6/75.7、并列 75.2/75.3/75.4、下游 75.9/75.5、示例区）。",
"B13":"自检五问：Q1 选 1 仓为何无可行、Q2 分仓唯一归属的主键兜底、Q3 3 仓省 15.20 万的来路、Q4 覆盖率怎么算 91.8%、Q5 cover vs full 库存差一倍。",
}
extra_t = {
"T+1": L("重心法（center of gravity）", "补题 1：中文生造词「重心法」——L47 给出重心法定义与何时用来缩小候选集"),
"T+2": L("次日达覆盖率 = 距离发货仓", "补题 2：新记号/公式「次日达覆盖率」——L49 给出公式与 91.8% 的算例，并说明不是按省份算"),
"T+3": L("部分唯一索引（只对 `status='active'` 的行建唯一约束", "补题 3：中文生造词「部分唯一索引」——L253 给定义与作用"),
}
c_answers = {
"C1":"删掉四张表（误区对照、反模式、自检等）正文仍讲得通：四笔成本、14 方案结果、仓容超限、分仓主键都在段落里先讲过；反模式表删掉后第 14 节正文的五句误区叙述仍覆盖同样内容。",
"C2":"仓网不是多开仓就快，要先看每个城市归哪个仓、仓装得下多少单。总成本要把仓租、干线、末端、库存持有四笔加起来算，还要用仓容卡住不行的方案。分仓规则一个城市只能归一个仓，铺货按各仓覆盖单量备，不要让每个仓都复制全量。",
"C3":"本轮从第 1 段读到第 97 段，没有跳读；最费劲的是第 74-81 段生产版：evaluate_scenario 的 LATERAL 分仓、超容 string_agg 与 activate 三关校验，要对照 psql 回显反复读三遍。",
}
r0 = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
print("filled", build(SRC, ART, overrides, batches, extra_t, c_answers, r0))
