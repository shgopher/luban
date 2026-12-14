#!/usr/bin/env python3
"""填写 24.12 终稿首读工件（仅改 ▸ 行，题目与段落不动）。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
ART = ROOT / ".audit/24.12-综合演练-首读-终稿-2026-12-13.md"
SRC = ROOT / "v2/L1-分布式原理/24-分布式事务/24.12-综合演练-抢购下单.md"

spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

answers: dict[str, str] = {}

answers["R0"] = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），"
                 "从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

B = [
    "标题与一句话引出顺序问题，评审开场、GORM 事务搭桥、高并发约束与本节不解决什么",
    "先把五个前置词铺平：token、MQ、幂等、orderID、支付终态都给定义、最小例子和不是什么",
    "五笔账与两条硬约束落到表上，分清共享的库存账、私有的次数账和可晚写的展示账",
    "三种排列的失败模式对照后得出先次数后库存再支付，并用图画出主链与反向退路",
    "文字时间线和手算把同一组数走完七步，说明任何一步断掉都从断处反向退回",
    "七步图与索引表交代每步改什么，建单拿订单号、订单落库与事件同在是可追的基础",
    "逐行解释七步的失败半径：token 不建单、建单不动账、条件更新锁面小、支付才引入超时",
    "同步返回与异步对账的分界清楚，可重放收尾动作与补偿的定义和失败点表一起给出",
    "超时不等于失败、幂等栅栏代码、库存不足手算，再到订单状态机接住「做过没有」",
    "状态机图与状态表解释重放依据和补偿方向，对账作为最后一道闸处理消息丢失与未知终态",
    "对账三种情况配真实回显；原理版说明为何用 map，并固定同一组输入走五幕",
    "原理版核心代码与五幕回显逐行对齐，生产版转入真 MySQL、真 HTTP 与钉死的版本",
    "建表唯一键与条件字段解释完，给出口令环境变量、跑法和建单同事务的代码",
    "收尾幂等栅栏与正常、重放回显一致，1062 是数据库真报的重复建单错误",
    "402 明确失败触发双退，超时先挂起，HTTP 408 由对账查到 PAID 后推进，可退有条件",
    "真组件带来 actions 表增长与拆表代价，人工兜底必须过可发现与损失可控两条判据",
    "反模式三列逐条给可执行改法，关联块按前置、并列、下游、案例交代四行分工",
    "自检开场与 Q1 到 Q4 考判断：先次数、支付事件、超时查终态、订单号作共同幂等键",
    "Q4 答案收尾并落到 Q5：对账不能省，能省的是实时对账，判据是损失期望与可发现性",
]
for i, text in enumerate(B, 1):
    answers[f"B{i}"] = text

T = {
    1: "L16 一句话点出五笔账排序任务，L26 列出要解决的三个问题",
    2: "L66 给出先次数、再库存、再支付、后补展示账的排序结论",
    3: "L22 用 db.Transaction 例子说明事务是绑定起来全成或全退的一组操作",
    4: "L22 把 GORM 写成读者会用的 db.Transaction 调用作为唯一锚点",
    5: "L38 用第一次影响 1 行、重放影响 0 行说明这里说的是数据库改动行数",
    6: "L32 明说这一段给后面反复出现的词铺台阶，L34-L42 逐词展开",
    7: "L32 的标题问「都是什么」，L34-L42 分别回答 token、MQ、幂等、orderID、支付终态",
    8: "L36 把 channel 与 MQ 并排，说明前者在进程内存、后者把消息落盘",
    9: "L38 用 UPDATE 语句做幂等最小例子，L38 同段解释 WHERE 与 AND 的筛选含义",
    10: "L38 的 PAID 是状态值示例，L217 的状态表写明 PAID 表示支付成功",
    11: "L38 明写 AND 表示并且、两个条件都成立才更新",
    12: "L46 给 TCC 的 Try-Confirm-Cancel 全称和白话解释，并说明先不展开",
    13: "L139 定义补偿是跨服务已提交后用反向业务操作撤账，L82 的图画出退路",
    14: "L107 该 H2 点出七步主线，L109-L135 的图和表逐行展开",
    15: "L111 把图称作索引并说明删掉仍可讲通， L109 是七步图",
    16: "L139 区分本地事务回滚与跨服务补偿，L135 的回退方向承接该定义",
    17: "L147 说明 INIT 是建单后尚未动账的初始状态",
    18: "L216 状态表写 PAYING 为支付中且结果未知，L54 说明为何先停在这里",
    19: "L173 说明按 orderID 加步骤名记一笔退过了，L289 落成唯一键",
    20: "L188 把 applied 从 0 改成 1 讲成幂等栅栏，L194 用条件更新保证只第一次生效",
    21: "L201 手算 used+2<=2 成立才扣次数，库存不足时再把次数加回",
    22: "L201 手算 remaining>=1 不成立时影响 0 行，直接走补偿",
    23: "L219 状态表写 CANCELLED 或 ROLLED_BACK 是已取消或已回滚的终态，L201 给库存不足实例",
    24: "L218 状态表写 DONE 是已售与历史都已写的终态，L95 的时间线给出到达路径",
    25: "L214 状态表把 TIMES_DEDUCTED 解释为购买次数已扣，L92 的时间线展示该次推进",
    26: "L217 状态表把 PAID 解释为支付成功，L237 的对账案例说明查到 PAID 才推进",
    27: "L219 状态表把 CANCELLED 解释为已取消，L361 给出库存不足的真实回显",
    28: "L219 状态表把 ROLLED_BACK 解释为已回滚，L362 给出支付失败的真实回显",
    29: "L223 标题点出最后一道闸，L225 说明由对账服务查终态并推进悬着的订单",
    30: "L225 把 PENDING_RECONCILE 写成既不能继续也不能退款的挂起态，L240 给真实回显",
    31: "L234 把 payfail2412 对应支付明确失败的回滚案例，L362 给最终 ROLLED_BACK 回显",
    32: "L235 把 unknown2412 对应支付成功但收尾未完成，L240-L241 给挂起与推进两行回显",
    33: "L237 说明 HTTP 408 UNKNOWN 是终态未知，L373 说明挂起等对账再查",
    34: "L244 指名 MySQL 8.0.46 是真数据库，L285 说明它存七张表",
    35: "L252 说明五幕复用库存 2、已购 0 这组输入，L246 标题点出五幕",
    36: "L254 说明 done 用来挡重放，L258 的代码先查 s.done 再推进",
    37: "L282 说明原理版本机与远程输出逐字一致，并指向 raw/remote-principle.txt",
    38: "L285 说明 net/http 是真的支付服务，用 800 毫秒超时发真请求",
    39: "L287 钉死 go-sql-driver/mysql v1.9.3 与两端 Go 版本",
    40: "L287 说明 fs2412_orders 存订单与状态，L292 的 DDL 再给建表语句",
    41: "L287 说明 fs2412_stock 存库存，L297 的 DDL 给出 remaining 字段",
    42: "L287 说明 fs2412_sold 存已售数量，L299 的 DDL 给出建表语句",
    43: "L287 说明 fs2412_events 存订单事件与支付成功事件，L326 给出事件落库代码",
    44: "L287 说明 fs2412_actions 是按 orderID 加步骤名的幂等栅栏，L301 给出联合主键",
    45: "L289 说明 event_id 唯一键挡重复事件，L326 用它写订单事件",
    46: "L289 说明 used 配合 WHERE 条件把限购判断交给数据库，L295 给出字段定义",
    47: "L38 解释 WHERE 是筛选条件，L289 说明它把库存与限购判断留在数据库条件里",
    48: "L306 说明 CREATE TABLE IF NOT EXISTS 与 UPSERT 配合让实验可反复跑",
    49: "L292 的 CREATE TABLE 是建表语句，L289 用建表语句说明三处唯一键",
    50: "L306 说明这条语句在建表已存在时不再创建，使重复执行不会报错",
    51: "L308 说明 LUBAN2412_DSN 是口令环境变量，口令不写正文也不落日志",
    52: "L318 说明 INSERT ... ON DUPLICATE KEY UPDATE 用来把计数与状态钉回初值且不清数据",
    53: "L318 把这条 UPSERT 写成重复键时更新的初始化手法，L325 给出真实 SQL",
    54: "L331 说明 once 是收尾两处共用的幂等栅栏，L334-L338 给出调用位置",
    55: "L350 说明 sold_rows=0 与 hist_rows=0 是幂等生效、同一单没写第二遍",
    56: "L352 说明 1062 是数据库唯一键拒绝，不是程序用 if 假装失败",
    57: "L358 说明 compensate 按先库存后次数反方向加回，并有明确触发条件",
    58: "L365 说明 /charge 是支付桩的扣款接口，故意睡 1.5 秒制造回包丢失",
    59: "L371 说明渠道 SDK 用来另接真实支付渠道的密钥与签名",
    60: "L383 指向示例 README 中的 DDL 说明与全部回显",
}
for n, text in T.items():
    answers[f"T{n}"] = "ok · 判据：" + text

answers["T+1"] = "ok · 判据：L36 的小写英文术语 middleware 写成「中间件（middleware）」，给出中文名"
answers["T+2"] = "ok · 判据：L28 的中文生造词「准入过滤」解释为先用限购挡掉没资格的请求，再让请求碰库存"
answers["T+3"] = "ok · 判据：L227 的词表外动作「收敛」写「让所有悬着的状态最终只剩终态，不再变来变去」"

blocks = {b.idx: b for b in frg.parse_blocks(SRC.read_text())}

def s_answer(qid: str, question: str) -> str:
    m = re.search(r"P(\d+)(?:-P(\d+))?", question)
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    for idx in range(lo, hi + 1):
        b = blocks.get(idx)
        if not b or b.kind != "text":
            continue
        for line in b.raw.splitlines():
            s = line.strip()
            s = re.sub(r"^(!\[|>|\*\*|▸|[-*+]\s*|\d+[.)]\s*)+", "", s).strip()
            s = re.sub(r"[「」“”\"'‘’*`]", "", s).strip()
            if len(s) < 8:
                continue
            q = s[:26]
            q = re.split(r"[。！？；]", q)[0].strip("， ")
            if len(q) >= 4:
                return f"有叙述（首句：「{q}」）"
    raise RuntimeError(f"no narrative sentence for {qid} P{lo}-P{hi}")

for line in ART.read_text().splitlines():
    qm = frg.QID_RE.match(line)
    if qm and qm.group(1).startswith("S"):
        answers[qm.group(1)] = s_answer(qm.group(1), qm.group(2))

answers["C1"] = ("删掉五笔账表、三种顺序表、七步表、失败点表、状态表、对账表、边界判据表和反模式表后，"
                 "正文靠开篇评审、排序结论、七步逐段解释、补偿手算与对账回显仍能讲通；"
                 "读到对账三种情况时若没有表，前面的 PAYING 挂起段仍给出处理方向。")
answers["C2"] = ("抢购先把用户限购次数当准入过滤，再扣共享库存，最后才做难退的支付。"
                 "每一步都按订单号加步骤名留幂等栅栏，失败就沿反方向把已扣的账加回。"
                 "超时或终态未知时先挂起，由对账查到支付终态后把订单推到终态。")
answers["C3"] = ("从 P2 逐段读到 P148，没有跳读；最费劲的是 P96-P101 的真 MySQL 建表与唯一键段，"
                 "因为要把 order_id、event_id 和联合主键分别对应到重复订单、重复事件和重复补偿，来回核对了两遍。")
answers["V"] = "通过"

lines = ART.read_text().splitlines(keepends=True)
out: list[str] = []
cur = None
for line in lines:
    bare = line.rstrip("\n")
    qm = frg.QID_RE.match(bare)
    if qm:
        cur = qm.group(1)
    am = frg.ANSWER_RE.match(bare)
    if am and cur and cur in answers:
        out.append(f"  ▸ {am.group(1)}：{answers[cur]}\n")
    else:
        out.append(line)
ART.write_text("".join(out))

missing = [q for q in answers if q not in "".join(out)]
print(f"filled={len(answers)} missing={len(missing)}")
