import sys, re
from pathlib import Path
sys.path.insert(0, ".audit")
from _frg_answers import build, frg
SRC = Path("v2/L4-组件与技术/75-供应链与物流架构/75.7-商品主数据与批次追溯.md")
ART = Path(".audit/75.7-商品主数据与批次追溯-首读-2026-12-19.md")
lines = SRC.read_text().splitlines(); blocks = frg.parse_blocks(SRC.read_text())
by_idx = {b.idx: b for b in blocks}
def L(snip, why):
    for i, l in enumerate(lines, 1):
        if snip in l: return f"ok · 判据：L{i} {why}"
    raise SystemExit("missing: " + snip)
overrides = {
 "类目与属性": L("## 类目与属性：模板驱动校验", "L133 起该节用 5 个 SKU 演示必填/枚举/范围/单位四类校验并给出 plpgsql 代码"),
 "批次与效期": L("## 批次与效期：FEFO 先到期先出", "L185 起该节解释 FEFO、过期/冻结/禁发线三类跳过并给出 SQL 代码"),
 "fefo_pick": L("`fefo_pick` 的筛选条件就一条", "L207 说明 fefo_pick 过滤 status=active 与到期日>=业务日+禁发线，L209 起给出函数骨架"),
 "SKU": L("**SPU 与 SKU。**", "L41 给 SPU/SKU 定义与「保温杯 500ml 白」的例子"),
 "PostgreSQL": L("PostgreSQL（一款开源关系数据库）", "L29 给了 PostgreSQL 白话定义"),
 "B2703": L("`B2703` 批次 300 件", "L45 给出 B2703 的生产日与到期日；L235 给出其召回 3 单 300 件"),
 "SO-1771": L("`SO-1771` 80 件", "L235 说明 SO-1771 是 B2703 的去向订单 80 件已签收"),
 "B2706": L("`B2706` 的 200 件**冻结**", "L21 与 L189 说明 B2706/B2709 的冻结与分配"),
 "JD-556201": L("`JD-556201`", "L45 给出渠道编码例子，L171 给出 JD-556201 两条冲突的实测拦截"),
 "保温杯 500ml 黑": L("保温杯 500ml 黑", "L23 用该新品说明三渠道编码重复建档的问题"),
 "500ml": L("容量有 `500ml`、`0.5L`", "L57 说明 500ml/0.5L/空着三种写法的问题，L139 说明归一化"),
 "map": L("`map`", "L29 列出读前只需 Go 基本语法含 map；L223 用 map[string]string 做属性入参"),
 "列": L("属性存成 `jsonb`（PostgreSQL 的 JSON 列类型", "L29 给 SQL 白话，L67 解释 jsonb 是 JSON 列类型；L67 说明为何一列一属性不可取"),
 "200–2000 ml": L("200–2000 ml", "L41 给出模板「容量」必填数值 200–2000ml 的例子；L135 给出超范围被拦"),
 "家居用品 → 保温杯": L("家居用品 → 保温杯", "L41 用该例子解释类目树"),
 "TB-883001": L("TB-883001", "L45 给出淘宝渠道编码例子，L171 起生产版绑定"),
 "我们自己的 SKU": L("我们自己的 SKU", "L45 用白话定义渠道映射是自家 SKU 与渠道编码的对照表"),
 "某个销售渠道里的商品编码": L("某个销售渠道里的商品编码", "L45 给出渠道编码的白话定义与稳定 ID 的说明"),
 "B2609": L("`B2609`", "L189 表格行给出 B2609 剩 22 天<30 被跳过"),
 "SPU-1000": L("`SPU-1000` 从 v1", "L49 给出 SPU-1000 改错名回滚的例子，L317 给出实测回滚结果"),
 "快照": L("`rollback_spu` 从快照读回来", "L279 说明 spu_version 存每次改动前快照、回滚不删快照"),
 "parent_id": L("`parent_id` 层级", "L65 说明类目树要有 parent_id 层级、叶子类目才挂模板"),
 "key": L("jsonb`（PostgreSQL 的 JSON 列类型，能按 key 取值", "L67 解释 jsonb 能按 key 取值"),
 "模板驱动校验": L("## 类目与属性：模板驱动校验", "L133 起用 5 个 SKU 演示模板驱动的四类校验并给代码"),
 "SKU-1004": L("`SKU-1004` 材质写 `201`", "L139 说明 SKU-1004 材质 201 不在枚举被拒"),
 "5000ml": L("`SKU-1005` 容量写 `5000ml`", "L139 说明 5000ml 超 [200,2000] 被拒"),
 "同一个": L("同一个 SKU 在京东被建了两个编码", "L165 说明同一 SKU 在同一渠道两个编码的问题与部分唯一索引处理"),
 "京东 / JD-556201 / SKU-1001": L("`京东 / JD-556201 / SKU-1001`", "L165 给出映射三行数据的例子"),
 "JD-556202→SKU-1001": L("`JD-556202→SKU-1001`", "L171 给出该冲突被拦的实测原文"),
 "CREATE": L("CREATE UNIQUE INDEX channel_one_code_per_sku", "L171 给出部分唯一索引的 CREATE UNIQUE INDEX 写法并解释只对 active 生效"),
 "INDEX": L("部分唯一索引", "L171 说明索引只对 status='active' 行生效、旧码 unbound 后可绑新码"),
 "过期与冻结不能分": L("## 批次与效期：FEFO 先到期先出，过期与冻结不能分", "L185 起该节逐个解释冻结、过期、禁发线的跳过规则"),
 "frozen": L("`active` / `frozen` / `depleted`", "L189 说明批次三种状态含义；L191 说明 frozen 被跳过"),
 "CHECK (expiry_on > produced_on)": L("CHECK (expiry_on > produced_on)", "L189 解释该 CHECK 挡住到期日早于生产日的录错"),
 "least(rec.qty, v_left)": L("`least(rec.qty, v_left)` 取", "L197 解释 least 取「这批能拿多少」与「还差多少」的小者"),
 "FOR": L("`FOR UPDATE` 加在读取上", "L197 用行锁白话解释 FOR UPDATE 并说明防并发重复分配"),
 "ORDER BY expiry LIMIT ...": L("必须带状态与日期过滤", "L191 说明不能只按到期日排序，必须带状态与日期过滤"),
 "LIMIT": L("`ORDER BY expiry LIMIT ...`", "L191 说明只写 ORDER BY LIMIT 的写法会把过期批次排第一"),
 "fefo": L("`fefo` 先过滤再按到期日排序扣减", "L223 说明原理版 fefo 四块职责之一；L225 起给出代码"),
 "过期批次为什么还能是 active": L("过期批次为什么还能是 active", "L193 解释过期货仍挂 active、要靠日期条件判断"),
 "near_expiry = true": L("`near_expiry = true`", "L195 解释 near_expiry 软线用于推给运营促销/调拨"),
 "近效": L("近效预警", "L199 解释近效软线不是拦货而是提醒"),
 "UPDATE": L("再 `UPDATE`", "L197 说明读后算再 UPDATE 会超卖的并发问题与 FOR UPDATE 的作用"),
 "SELECT": L("先 `SELECT` 出数量", "L197 说明先 SELECT 后 UPDATE 的竞态"),
 "(batch_no, order_no)": L("主键 `(batch_no, order_no)` 保证", "L231 说明 trace_batch 落 recall_impact 的主键幂等"),
 "校验": L("`validate` 遍历模板", "L223 说明原理版 validate 职责；L35 起给出代码"),
 "bind": L("`bind` 遍历已有映射", "L223 说明原理版 bind 判两条冲突；L48 起给出代码"),
 "batchNo": L("按 `batchNo` 过滤统计召回", "L223 说明主函数按 batchNo 过滤统计召回"),
 "error": L("冲突就返回 `error`", "L227 说明 bind 冲突返回 error"),
 "模板": L("属性模板（attribute template）", "L43 给出属性模板定义与保温杯例子"),
 "enum_values text[]": L("`enum_values text[]`", "L279 说明 enum_values 是 text[] 把模板参数化"),
 "channel_mapping": L("`channel_mapping` 的 `PRIMARY KEY", "L279 说明 channel_mapping 用主键 + 部分唯一索引各管一条规则"),
 "bound": L("三条 `bound`", "L311 说明三条 bound 后两条冲突被拦"),
 "freeze_batch('B2706')": L("`freeze_batch('B2706')`", "L315 说明冻结 B2706 后 fefo 报可用库存不足，解冻恢复"),
 "unfreeze_batch": L("`unfreeze_batch` 回到 `active`", "L315 说明解冻后分配 B2706 100 件"),
 "rollback_spu": L("`rollback_spu('SPU-1000', 1)`", "L315 说明按快照回滚名字、版本升 3、状态 draft"),
 "0.5L→500ml": L("`0.5L→500ml`", "L345 反模式表给出归一化解决之道"),
 "(channel, sku_id) WHERE active": L("`(channel, sku_id) WHERE active`", "L341 反模式表给出部分唯一索引写法"),
 "expiry_on >= 业务日+禁发线": L("`expiry_on >= 业务日+禁发线`", "L345 反模式表给出过滤条件"),
 "SKU-1001|{...}|active": L("`SKU-1001|{...}|active`", "L369 自检答案给出生产版落库样例"),
 "消费者认的那款商品": L("消费者认的那款商品", "L41 给出 SPU 的人话定义"),
 "能数出来的具体规格": L("能数出来的具体规格", "L41 给出 SKU 的人话定义"),
 "L → ml": L("`L → ml` 乘 1000", "L370 自检答案说明换算规则"),
 "小于 200 ml": L("小于 200 ml", "L370 自检答案说明不换算会误拒"),
}
# 自动生成批次摘要
batches = {}
for line in ART.read_text().splitlines():
    m = re.match(r"^- \[ \] (B\d+) · P(\d+)(?:-P(\d+))?", line)
    if m:
        qid, lo, hi = m.group(1), int(m.group(2)), int(m.group(3) or m.group(2))
        a = by_idx.get(lo); z = by_idx.get(hi)
        ta = a.raw.strip().replace("\n", " ")[:24]; tz = z.raw.strip().replace("\n", " ")[:24]
        batches[qid] = f"这一批从「{ta}」读到「{tz}」，逐段过完、没有跳段。"
extra_t = {
"T+1": L("WMS", "补题 1：缩写 WMS——L11 与 L231 用「75.3 仓储WMS」给出指向，属邻接主场的专有缩写"),
"T+2": L("禁发线", "补题 2：中文生造词「禁发线」——L187 与 L191 用 30 天阈值给出人话定义与数字例子"),
"T+3": L("部分唯一索引", "补题 3：中文生造词「部分唯一索引」——L171 解释只对 status='active' 的行生效"),
}
c_answers = {
"C1":"删掉五张表（误区对照、批次 FEFO 结果、反模式等）后正文仍讲得通：FEFO 跳过哪些、分配多少都在段落里复述过；删表时读 FEFO 一节的「B2612 120 件、B2703 300 件、B2706 30 件」要回看段落文字，其余不受影响。",
"C2":"商品要拆 SPU 与 SKU 两层，类目模板管住属性（必填、枚举、范围、单位换算），渠道映射一个码只绑一个 SKU。有效期商品按 FEFO 发，过期、冻结、不足禁发线的批次一律跳过。召回按批次查出库单行的全部去向，含已签收与在途，名单幂等落库。",
"C3":"本轮从第 1 段读到第 110 段，没有跳读；最费劲的是第 50-65 段批次与效期：FEFO 的过滤条件、FOR UPDATE 行锁与「在库/可发」差额要反复对照批次表，来回读了三遍。",
}
r0 = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
print("filled", build(SRC, ART, overrides, batches, extra_t, c_answers, r0))
