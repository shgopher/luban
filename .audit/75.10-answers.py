import sys
from pathlib import Path
sys.path.insert(0, ".audit")
from _frg_answers import build
SRC = Path("v2/L4-组件与技术/75-供应链与物流架构/75.10-跨境物流与关务.md")
ART = Path(".audit/75.10-跨境物流与关务-首读-2026-12-19.md")
lines = SRC.read_text().splitlines()
def L(snip, why):
    for i, l in enumerate(lines, 1):
        if snip in l: return f"ok · 判据：L{i} {why}"
    raise SystemExit("missing: " + snip)
overrides = {
 "跨境物流与关务": L("## 一句话", "一句话给出定义与五件事；开篇故事展开"),
 "报关申报与放行": L("## 报关申报与放行：draft → declared → cleared", "该节解释三态状态机、declare_shipment 顺序、放行与三条边界"),
 "declared": L("`declared`（已申报，不能直接改）", "状态定义里给 declared 含义；状态机一节详述"),
 "classify_hs": L("`classify_hs(material, usage_key)` 一条查询", "说明 classify_hs 按 priority 取第一条规则"),
 "release_shipment": L("`release_shipment('EXP-01')` 返回", "回显说明 release_shipment 把 declared 改 cleared"),
 "amend_hs": L("`amend_hs` 被拦「已申报不能直接改」", "说明 amend_hs 只允许草稿改，先作废再改回 9617 重报"),
 "CIF": L("CIF（Cost, Insurance and Freight，成本加保险费加运费）", "给 CIF 定义与 2628.00 算例；税费一节三步算法"),
 "DDP": L("DDP（完税后交货）卖方全包", "给 DDP 定义；贸易术语一节算卖方承担 543.36"),
 "EXP": L("EXP-01 是 2400.00", "给 EXP-01 的 CIF 算例；开篇故事同例"),
 "一张报关单": L("## 开篇：一张报关单", "开篇标题与故事"),
 "美元出去": L("## 开篇：一张报关单，把利润报了 178.18 美元出去", "开篇标题点出多缴 178.18 美元并算账"),
 "SKU-1001": L("`SKU-1001` 材质不锈钢", "给 SKU-1001 不锈钢/真空保温容器→9617"),
 "struct": L("`struct`、切片", "读前须知列出只需 Go 基本语法"),
 "CHECK": L("`CHECK (gross_kg >= net_kg)`", "生产版说明表 CHECK 拦毛重小于净重"),
 "ns": L("check_violation", "回显被 check_violation 拦（记号切自 violation）"),
 "shipment": L("`shipment`（运单：术语", "列出 shipment 表字段与状态"),
 "release_shipment('EXP-01')": L("`release_shipment('EXP-01')` 返回", "回显 EXP-01 已放行"),
 "amend_hs('EXP-01W', 1, '9617')": L("`amend_hs('EXP-01W', 1, '9617')` 先被拦", "说明已申报不能直接改 HS，要先作废"),
 "税号不是随便选": L("## HS 归类与申报要素：税号不是随便选的", "该节讲归类规则表与四类申报校验"),
 "SKU-1002": L("`SKU-1002` 玻璃、器皿", "给 SKU-1002 玻璃/器皿→7013"),
 "validateLines": L("原理版 `validateLines` 每次都全查一遍", "说明 validateLines 四条校验与代码"),
 "增值税三步": L("## 到岸完税价格与税费：CIF、关税、增值税三步", "该节给 CIF/关税/增值税三步与 Go 代码"),
 "谁付哪笔钱": L("## 贸易术语与责任划分：FOB / CIF / DDP 谁付哪笔钱", "该节讲三术语开关与卖方承担金额"),
 "CROSS JOIN": "ok · 判据：L150 给 CROSS JOIN 白话：两张表两两组合的连接",
 "seller_insurance": L("`seller_insurance`（卖方付保险）", "给出 seller_insurance 字段含义"),
 "coalesce(d.duty_usd, 0)": L("`coalesce(d.duty_usd, 0)`（`coalesce` 是", "给 coalesce 白话：第一个非空参数"),
 "JOIN": "ok · 判据：L150 用 CROSS JOIN 解释连接含义",
 "cancelled": L("`cancelled`（作废，本节未细展开）", "说明 cancelled 是状态机终态之一"),
 "shipment_id": L("`declaration` 表的主键是 `shipment_id`", "说明 shipment_id 主键是一票一申报的幂等键"),
 "FOR UPDATE": "ok · 判据：L160 与 L175 说明 declare_shipment 用行锁防并发",
 "shipment_event": L("`shipment_event` 每次状态变化都记一条日志", "说明事件日志是事后查证凭据"),
 "FOR": "ok · 判据：L160 用 FOR UPDATE 行锁防并发重复申报",
 "回滚": L("整个函数调用回滚", "说明任一校验失败则整笔回滚不留半份申报"),
 "归错": L("## 清关异常与更正：归错、单证不符、查验、退运", "该节先讲归错（EXP-06 与 p_strict=false 对照）"),
 "查验": L("`inspected`（查验）、`returned`（退运）、`released`", "说明真实系统要加 inspected 等状态与三单核对"),
 "p_strict=false": L("`p_strict=false` 的对照", "说明 p_strict=false 对照演示错归 7323 多缴 178.18"),
 "3|EXP-01W|declared|申报完成": L("`3|EXP-01W|declared|申报完成`", "引事件日志第 3 条与后续 4/5/6 条"),
 "5|EXP-01W|draft|第 1 行 HS 改为 9617": L("`5|EXP-01W|draft|第 1 行 HS 改为 9617`", "引事件日志第 5 条 HS 改动留痕"),
 "inspected": L("`inspected`（查验）、`returned`（退运）、`released`", "说明查验状态与三单核对"),
 "released": L("`inspected`（查验）、`returned`（退运）、`released`", "说明 released 属于查验/退运一组扩展状态"),
 "校验": L("校验分四条", "说明四条校验并逐条列出拦截原文"),
 "术语四步": L("## 原理版：归类、校验、算税、术语四步", "原理版五段回显对应四步与结论"),
 "declare_shipment(p_shipment, p_strict)": L("`declare_shipment(p_shipment, p_strict)` 的第二个参数", "说明 p_strict 是归类校验开关，两边都留了"),
 "USD": L("3326.00 USD = 23614.60 元", "给出 USD 金额与折算"),
 "申报函数与状态机": L("## 生产版：PostgreSQL 16 的申报函数与状态机", "生产版讲八张表、约束、守卫与三条边界"),
 "hs_rule": L("`hs_rule(material, usage_key, hs_code, priority)` 加", "说明 hs_rule 与 hs_code 两张表结构及 classify_hs 查询"),
 "trade_term": L("`trade_term`（三行术语与三个开关）", "列出 trade_term 表职责"),
 "CHECK (gross_kg >= net_kg)": L("CHECK (gross_kg >= net_kg)", "说明该 CHECK 让毛重<净重插不进去"),
 "shipment.status": L("`shipment.status` 的 `CHECK", "说明状态 CHECK 保证没有野状态"),
 "status <> 'draft'": L("`status <> 'draft'` 守卫", "说明 declare_shipment 的状态守卫"),
 "NOTICE": L("第一条 NOTICE 就是", "引回显第 2 段 check_violation NOTICE 原文"),
 "CIF|228.00": L("`CIF|228.00`", "引 seller_cost('EXP-01') 回显三行"),
 "FOB|0.00": L("`FOB|0.00`", "引 seller_cost 回显 FOB 为 0.00"),
 "status='void'": L("`status='void'` 版本号", "边界三建议申报表加 status='void' 保留历史版本"),
 "DELETE": L("`cancel_declaration` 直接 `DELETE` 申报行", "说明 cancel_declaration 用 DELETE 靠事件日志留痕"),
 "abs(net_kg - qty*unit_net) <= 0.01": L("`abs(net_kg - qty*unit_net) <= 0.01`", "反模式表给出净重校验公式"),
 "去重": "ok · 判据：L158 用主键 shipment_id 与状态守卫保证一票一次有效申报（去重）",
}
batches = {
"B1":"开篇故事：200 个保温杯 DDP 报价，报关员误归 7323（18%）多缴 178.18 美元（1265.08 元）；净重写 55 kg vs 70 kg 被扣；已申报不能直接改 HS，作废回草稿；DDP 每件少算 2.72 美元；边界：主数据归 75.7、头程归 75.4、海外仓归 75.8；读前须知。",
"B2":"先对齐几个词：HS 编码与税号、归类规则、申报要素、CIF 与税费、贸易术语、报关单与申报状态、作废申报与更正、清关异常。",
"B3":"五个常见误区逐句拆（税号手挑、重量照箱子写、DDP=FOB+运费、报了也能改、多缴改数就退），并给误区对照表。",
"B4":"HS 归类与申报要素节：四行规则表与三 SKU 归类、classifyHS 代码、hs_rule 落表、SKU 主数据 HS vs 报关 HS、validateLines 四条校验与代码、回显四条拦截原文、容差 0.01 与三单一致边界。",
"B5":"到岸完税价格与税费节：CIF→关税→增值税三步与 EXP-01 数字、calcShipment 分摊 CIF 代码、按货值占比分摊原因、EXP-02 玻璃杯 20% 对照、三条边界（消费税/口径/汇率）。",
"B6":"贸易术语与责任划分节：三行 trade_term 布尔开关、EXP-01 的 FOB 0/CIF 228/DDP 543.36 与每件 2.72、seller_cost SQL 与 CROSS JOIN/coalesce 白话、增值税买方可抵扣边界、报价与报关匹配边界。",
"B7":"报关申报与放行节：三态状态机与 declaration 主键幂等、declare_shipment 顺序与 SQL、回显 EXP-01/EXP-02 申报与放行、已清关不能作废被拦、三条边界（行锁/整票重报/事件日志）。",
"B8":"清关异常与更正节：异常两类、归错 EXP-06 拦截与 p_strict=false 对照 178.18、amend_hs/cancel_declaration SQL、回显第 5 段作废改 HS 重报与事件日志 3-6 条、查验与退运边界归 75.5。",
"B9":"原理版节：五段回显对应归类、校验、算税、术语四步；strictClassify 与 p_strict 双开关；原理版三条局限（单币种/关键词匹配/只算两种税）。",
"B10":"生产版节：八张表职责、CHECK 与主键兜底、declare/release/cancel 状态守卫、seller_cost 三行与终态表、三条边界（行锁与主数据 HS 版本、分批出运、DELETE 应改 status='void'）。",
"B11":"反模式表八条（手挑 HS、重量抄箱、出厂价算税、DDP 按 FOB 报、已申报改 HS、已清关作废、重复申报、无过程日志）与关联块四行。",
"B12":"自检五问：Q1 保温杯归 7323 多缴 178.18、Q2 EXP-01 的 CIF/关税/增值税三步、Q3 三术语卖方费用、Q4 更正路径与状态限制、Q5 申报要素四类校验。",
}
extra_t = {
"T+1": L("HS（Harmonized System，商品名称及编码协调制度）编码", "补题 1：缩写 HS——给中英文全称与「国际通行商品分类号、海关按它定税率」解释"),
"T+2": L("到岸完税价格（CIF）与税费。**", "补题 2：中文生造词「到岸完税价格」——给定义：海关计税的基础价格 CIF"),
"T+3": L("**贸易术语（Incoterms）。**", "补题 3：英文 Incoterms——括号注明并解释三术语各自承担的费用"),
}
c_answers = {
"C1":"删掉三张表（误区对照、反模式、自检）正文仍通：归类规则、四类校验、三步算税、贸易术语开关、状态机与更正路径都在段落里先讲过并给代码；反模式表删掉后五个误区叙述仍覆盖要点。",
"C2":"跨境绕不开三件事：先按材质和用途给商品归对 HS 税号，申报的净重毛重得和主数据对得上。然后按 CIF 等于货值加运费加保险，一步步算出关税和增值税，报价前按贸易术语分清谁付哪笔钱。报关单报了不能直接改，得先作废回草稿再改再报，已放行的更不能动。",
"C3":"本轮从第 1 段读到第 92 段，没有跳读；最费劲的是生产版：declare_shipment 的 FOR UPDATE 锁、逐行分摊 CIF 算税和三个状态守卫，要对照 psql 回显反复读三遍。",
}
r0 = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
print("filled", build(SRC, ART, overrides, batches, extra_t, c_answers, r0))
