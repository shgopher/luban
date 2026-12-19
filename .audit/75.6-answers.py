import sys
from pathlib import Path
sys.path.insert(0, ".audit")
from _frg_answers import build
SRC = Path("v2/L4-组件与技术/75-供应链与物流架构/75.6-采购与供应商协同.md")
ART = Path(".audit/75.6-采购与供应商协同-首读-2026-12-19.md")
lines = SRC.read_text().splitlines()
def L(snip, why):
    for i, l in enumerate(lines, 1):
        if snip in l: return f"ok · 判据：L{i} {why}"
    raise SystemExit("missing: " + snip)

overrides = {
 "采购与供应商协同": L("## 一句话", "L15「一句话」把协同拆成状态机采购单、供应商分级、ASN 交期、幂等收货、三单匹配五件事"),
 "采购单": L("## 一句话", "L15 与 L35 给出采购单定义与八状态流转；L85 起是白名单迁移表"),
 "交期协同": L("交期协同（delivery collaboration）", "L41 给了中英文名、白话定义与 ASN 例子"),
 "match_invoice": L("`match_invoice` 算可付金额", "L254 说明 match_invoice 算可付金额并落 match_result；L305 起是函数体"),
 "PostgreSQL": L("PostgreSQL（一款开源关系数据库）", "L29 给了 PostgreSQL 的白话定义（一款开源关系数据库）"),
 "重试": L("幂等（idempotent）是同一个操作", "L43 用「网络超时被重发两次收货」解释重试与幂等的含义"),
 "索引": L("部分唯一索引", "L254 与 L353 说明唯一索引只对有效行生效，保证同一 ASN 行只有一张有效收货单"),
 "PO-1001": L("同一张采购单 `PO-1001`", "L21 用 PO-1001 的三本账开篇，L124 给出它的超收数字"),
 "closed": L("`closed` 只能经审批重开", "L93 说明 closed 之后收货被拒；L87 表格行给出 closed 语义"),
 "先对齐几个词": L("## 先对齐几个词", "L33 说明为什么先对齐词，L35-L51 逐词给定义+最小例子"),
 "qualified": L("85–91.9 合格（`qualified`，正常下单）", "L110 给出 qualified 含义（综合分 85-91.9 合格、正常下单）"),
 "OTD": L("OTD（On-Time Delivery，准时交付率）", "L39 给了中英文全称与按批/按件两种分母的例子"),
 "duplicate": L("第二次应该返回「重复」", "L43 用「第二次返回 duplicate」的最小例子解释幂等；L140 说明为什么先判 duplicate"),
 "matched": L("都不命中才 `matched`", "L148 说明三条挂起判据都不命中才 matched"),
 "采购计划到采购单": L("## 采购计划到采购单", "L83 起讲补货信号→请购→审批→采购单的流转并给出 SQL 代码块"),
 "approved": L("推到 `approved`（已审批）", "L79 写明 draft→approved→sent→confirmed 各状态中文含义"),
 "confirmed": L("推到 `approved`（已审批）", "L79「供应商确认接单」给出 confirmed 语义，L87 表格给出其迁移"),
 "received": L("自动变 `received`", "L93 说明合格实收≥采购数量自动变 received"),
 "receive_goods": L("`receive_goods` 的第一道判断", "L93 说明 receive_goods 是收货函数；L254 起给出函数体"),
 "THEN": L("`IF v_status NOT IN", "L93 片段里 THEN 是 SQL 条件语句的「那么」，L248 起有完整 IF...THEN 写法"),
 "EXCEPTION": L("`IF v_status NOT IN", "L93 片段 RAISE EXCEPTION 被引为「被发现就报错拦下」"),
 "UPDATE": L("带状态条件的 `UPDATE`", "L95 解释 UPDATE ... WHERE status='sent' 的作用（只有已发出的单能确认）"),
 "CHECK": L("`po.status` 用 `CHECK` 限死", "L254 说明 CHECK 约束限死 8 个状态"),
 "WHERE": L("带状态条件的 `UPDATE`", "L95 的 WHERE status='sent' 是更新条件，L353 边界 2 又解释了索引的 WHERE status='active'"),
 "供应商": L("## 供应商准入与绩效", "L105 标题即供应商准入与绩效，L107 先讲准入四关再讲绩效"),
 "pending": L("从 `pending` 变成正式分级", "L107 说明未准入是 pending，四关过后进合格名录分级"),
 "超收": L("`1,200 × 102% = 1,224`", "L136 给出超收 50 件（4.17%）与容差上限 1224 的算法；L45 先给了同一算法的白话版"),
 "gr_naive": L("对照表 `gr_naive` 的做法", "L132 指出 gr_naive 是没有幂等/容差的对照表，照收 1250 件多付 625.00 元"),
 "同一张 ASN 行的第二次收货请求应该返回": L("同一张 ASN 行的第二次收货请求应该返回 `duplicate`", "L140 解释了为什么 duplicate 要先于状态判断"),
 "maxRecv": L("`maxRecv` 用了整数乘法", "L222 解释用整数乘法避免浮点误差让上限多 1 件"),
 "≤": L("可付数量 = min", "L161 用「三者取小」把 ≤ 的含义写清，L190 起有 102% 示例"),
 "PO-1003": L("再看 `PO-1003`", "L186 说明 PO-1003 单价 2050 分高出 2.5%、超 0.5% 容差、可付 10000"),
 "performance": L("`performance` 结构体", "L193 说明 performance 是供应商季度汇总结构体"),
 "grade": L("`grade` 用阈值分级", "L193 说明 grade 按阈值分级"),
 "match": L("`match` 按三条判据", "L193 说明 match 按三条判据给出状态、应付与差异；L214 起是函数体"),
 "int64": L("存成 `int64`", "L205 解释金额以分为单位存 int64 避免浮点误差"),
 "yuan": L("`yuan`（分转元字符串）", "L209 说明 yuan 是分转元字符串的辅助函数"),
 "payable": L("`payable` 乘的是", "L222 说明 payable 乘合同价而不是发票价"),
 "l.invPrc": L("`payable` 乘的是", "L222 用 l.price 与 l.invPrc 对比说明可付金额乘合同价"),
 "go1.27.1 linux/arm64": L("go1.27.1 linux/arm64", "L226 给出实测环境 go1.27.1 linux/arm64 并说明是真实输出"),
 "状态机": L("## 生产版：PostgreSQL 16 把状态机", "L254 标题与 L254 正文把状态机放进 CHECK 约束与函数守卫"),
 "postgres:16-alpine": L("本机 Docker 用 `postgres:16-alpine`", "L254 给出具名镜像 postgres:16-alpine 与实测版本 16.16"),
 "gr": L("`gr` 上建 `UNIQUE INDEX", "L254 说明 gr 是收货单表、上面建部分唯一索引"),
 "INDEX": L("`UNIQUE INDEX ... WHERE status='active'`", "L254 说明 UNIQUE INDEX 的作用（唯一索引保证同一 ASN 行一张有效单）"),
 "SELECT": L("`SELECT ... FOR UPDATE` 是行锁", "L274 用白话解释 SELECT ... FOR UPDATE 是行锁"),
 "BETWEEN": L("CHECK (qualified_qty BETWEEN 0 AND received_qty)", "L274 引用 CHECK 约束里 BETWEEN 0 AND received_qty 的写法并解释合格数不能大于实收数"),
 "INSERT": L("就算有人绕过函数直接 `INSERT`", "L274 说明绕过函数直接 INSERT 也会被 CHECK 拒绝"),
 "\\\\echo": L("省略了 `\\echo` 标题之间的空行", "L281 说明回显里 \\echo 是 psql 打印标题的命令"),
 "列": L("逐行比三样", "L148 与 L161 用「列」的语境说明逐行逐列核对；L157 四张发票结果为列式数据"),
 "DO": L("`DO` 块接住后打了一行 NOTICE", "L338 说明 DO 块接住异常并打 NOTICE"),
 "PO-1006": L("`PO-1006` 先收 50 件", "L340 说明 PO-1006 是关闭后补收测试的采购单及完整状态流转"),
 "reopen_po": L("走 `reopen_po` 回到 `confirmed`", "L340 解释 reopen_po 把 closed 改回 confirmed（需审批）"),
 "closed → confirmed": L("`reopen_po`（`closed → confirmed`", "L344 说明重开是把 closed 改回 confirmed，需审批"),
 "shadow": L("`receive_guard` 配置切成 `shadow`", "L344 解释影子模式：超收只记 NOTICE 不拦，用于新规则先观察"),
 "CONFLICT": L("`ON CONFLICT ... DO UPDATE` 幂等覆盖", "L344 说明 match_invoice 可重入，重复调用按 ON CONFLICT 覆盖"),
 "voided": L("`gr` 的部分唯一索引让「作废后可以重新收」成立", "L353 说明 voided 行不算有效，撤销后同一 ASN 行可再收一次"),
 "README": L("tools/examples/75.6-procurement/README.md", "L353 给出示例区 README 的相对路径链接"),
 "(asn_no, line_no)": L("`(asn_no, line_no)` 部分唯一索引", "L356 反模式表给出幂等键为 (asn_no, line_no) 的部分唯一索引"),
 "diff_cents": L("`match_result` 存 `reason` 与 `diff_cents`", "L366 说明 match_result 存 reason 与差异金额并给三条收尾路径"),
 "ATP": L("ATP 与库存位置口径", "L377 关联块里标注 ATP 与库存位置口径在 75.2 讲，属引用指向的邻接术语"),
 "ENFORCE": L("`receive_guard` 支持 `shadow` 影子模式", "L368 说明先 shadow 记录不拦，再切 enforce 全量拦"),
}
batches = {
"B1":"标题、一句话承诺、开篇小林的三本账与五件事，并声明不解决的三个邻接主题与读前只需 Go 基本语法。",
"B2":"先对齐词：请购单与采购单、供应商准入与绩效、OTD 按批与按件、交期协同与 ASN 的各自定义与最小例子。",
"B3":"顺次对齐收货单与幂等、超收与单价容差、三单匹配与可付金额、挂起/贷项/状态机；然后五个误区开到第二句。",
"B4":"误区第三到第五句并给出误区对照表；进入采购计划到采购单：补货信号→请购→审批→draft/approved/sent。",
"B5":"为什么要有白名单状态机、八状态迁移表与 CHECK/UPDATE 代码块；随后是供应商准入四关。",
"B6":"绩效按批 98.0% 与按件 87.6% 的分母差异、综合分公式与分级阈值、三家供应商绩效表与 A/B 差距解读。",
"B7":"交期协同的变更记录、ASN 只是预告、PO-1001 超收 50 件（4.17%）三种处理、生产版超收拦截 SQL 与 duplicate 先判。",
"B8":"场景对照表、2% 容差的业务取法与 0 容差边界；收货与对账开篇：金额对上就付的漏洞、三条判据、四张发票三位小数结果。",
"B9":"PO-1001 截到 1224 的差异口径、PO-1003 单价差 2.5%、差异三种收尾；原理版的分段说明、分单位整数、容差常量与 match 片段。",
"B10":"原理版真实输出四段与解读（S-A 两口径、PO-1004 只看金额被放过、容差边界）；生产版开头为何把纪律放进约束函数、幂等索引与收货守卫代码。",
"B11":"收货函数三处要点（幂等先判、行锁、CHECK 兜底）；生产版实跑回显：绩效、失败路径 1-4、三单匹配、汇总、可退、影子模式、主表终态。",
"B12":"逐段读回显的四条失败路径、可退四动作（void_gr / reopen_po / shadow / 幂等覆盖）与三条边界（行锁死锁、部分唯一索引、业务账边界）。",
"B13":"反模式表八条、关联块四行、自检说明与 Q1（按批/按件 OTD）、Q2（超收 1250 与 1224）、Q3（duplicate 为何先判）的答案。",
"B14":"Q4（金额对上不能放行、可付金额算法）与 Q5（closed 重开、撤收货、影子模式）的答案，收尾。",
}
extra_t = {
"T+1": L("逐行摆在一起核对", "补题 1：中文生造词「逐行」——L47 用三单匹配逐行核对（数量/单价/合格实收）给出人话定义与最小例子"),
"T+2": L("部分唯一索引", "补题 2：中文生造词「部分唯一索引」——L254 与 L353 说明它只对 status=active 的行生效，保证作废后可重收"),
"T+3": L("影子模式", "补题 3：动作「影子模式」——L344 解释了 receive_guard=shadow 先记录不拦、观察后再切 enforce"),
}
c_answers = {
"C1":"删掉五张表（误区对照、状态迁移、场景对照、供应商绩效、反模式）后正文仍读得通：状态迁移与容差数字、绩效口径都在段落里先写过再给表；删表时读状态机那段需要回看正文的「confirmed → partially_received → received → closed」文字描述，其余各段不受影响。",
"C2":"采购单是一张有状态机的合同：关了不能收，重试不能重复记，超收超容差要拦。供应商绩效必须按件算 OTD 再加权，否则晚到的大单会被按批次的百分比藏起来。付款要逐行三单匹配，可付金额取三者最小乘合同价，差异挂起留原因。",
"C3":"本轮从第 1 段读到第 110 段，没有跳读；最费劲的是第 81-92 段生产版：收货函数的 IF/EXCEPTION 与 FOR UPDATE 行锁、部分唯一索引、11 段 psql 回显要逐行对上 PO 状态，来回读了三遍。",
}
r0 = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
print("filled", build(SRC, ART, overrides, batches, extra_t, c_answers, r0))
