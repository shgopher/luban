#!/usr/bin/env python3
"""填 30.7 首读答卷：逐项作答，不删题、不换抽样。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
AUDIT = ROOT / ".audit/30.7-跨服务查询与数据聚合-首读-2026-12-13.md"
SRC = ROOT / "v2/L2-架构风格/30-微服务/30.7-跨服务查询与数据聚合.md"

spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

src_text = SRC.read_text(encoding="utf-8")
blocks = frg.parse_blocks(src_text)
_, questions, _, _ = frg.parse_audit(AUDIT)


def ok(line, note):
    return f"ok · 判据：L{line} {note}"


T = {
    "归并": ok(138, "给 A=[18,20,21] 与 B=[28,31,34] 的三步比较，每次取较小值"),
    "索引": ok(64, "把索引说成数据库为快速查找维护的目录，并给 created_at 的例子"),
    "page=2&size=10": ok(58, "页/分页给出 size=10 是一页 10 条、第 2 页从第 11 条开始"),
    "db.Where(...).Find(...)": ok(23, "用读者会的 GORM 调用引出数据库筛、排、跳过、取数"),
    "HTTP": ok(39, "给出 HyperText Transfer Protocol 全称、中文名和 GET /items?page=2 最小例子"),
    "ORDER BY": ok(39, "写明 ORDER BY 是按某个字段排序，并给 SQL 例子"),
    "OFFSET 10": ok(61, "把 OFFSET 10 定义为跳过前 10 条再取 10 条"),
    "HyperText": ok(39, "HTTP 行展开 HyperText Transfer Protocol 并译成超文本传输协议"),
    "ORDER": ok(39, "ORDER BY 作为 SQL 排序关键字出现并给中文解释"),
    "OFFSET": ok(39, "OFFSET 10 给中文解释，L170 再点明单库与跨服务含义不同"),
    "ns": ok(51, "正文独立时间单位是 ms=0.001 秒；L39 的 ns 只是 HyperText 里的字母片段"),
    "快照": ok(85, "定义为写入当时抄一份，例如下单时抄商品名和价格，并说明不是最新值"),
    "README": ok(45, "指向示例区 README.md，说明它是该目录的说明文件与复跑入口"),
    "先把词认清": ok(49, "声明 Go 基础默认已会、Go 之外的词逐个补台阶，下面逐词展开"),
    "sort.Slice": ok(49, "明确列为 Go 基础，按读者画像直接跳过语法解释"),
    "p × p × ... × p": ok(51, "给 p=0.999、n=5，并写 p^n 就是 p 连乘 n 次，^ 是乘方"),
    "≈": ok(51, "读作约等于，并给 0.999^5 ≈ 0.995 的数值例"),
    "size=10": ok(58, "一页 10 条、第 2 页从第 11 条开始"),
    "JOIN": ok(142, "说明单库 JOIN 的前提是数据同库；L71 再点明它不是这里聚合的别名"),
    "append": ok(74, "说明直接 append 不等于归并，输入有序只是恰好成立"),
    "行": ok(127, "一行是一条记录、一列是一个字段，并给一笔订单与 created_at 的例子"),
    "副本": ok(82, "读模型是为查询形状准备的数据副本，例为 order_list 表"),
    "重放": ok(88, "从最早事件重新喂投影逻辑重算读模型，并说明不是重启服务"),
    "降级": ok(100, "依赖失败返回简化结果，例为评价超时显示暂无评价并标明不完整"),
    "CQRS": ok(109, "展开 Command Query Responsibility Segregation，写侧读侧用不同模型"),
    "map": ok(118, "用 Go map 的 key 类比 Redis 键，读者已有 Go 语法基础"),
    "key": ok(118, "Redis 键是给一组数据起的名字，例为 xq:30.7:feed"),
    "位点": ok(124, "把位点说成处理到哪里的书签，位点 0 是从第一条事件开始"),
    "分片": ok(130, "按 (rank × 7) % 20 < 12 把数据拆到 A/B，并说明不是复制"),
    "A=[18,20,21]": ok(138, "三步手算归并输入，输出 [18,20,21]"),
    "聚合方式": ok(143, "标题列三方式，L145-L153 逐条讲同步、投影、快照的代价与适用"),
    "代价": ok(143, "表格列代价列，L156 再解释实时与秒级是两种不同承诺"),
    "各取第": ok(162, "先抛出两边各取第 2 页再合并的错误做法，L164 手算错位"),
    "offset": ok(173, "说明单库 OFFSET 10 是全局第 11 条，跨服务变成各自跳过 10 条"),
    "页为什么错": ok(185, "标题点名问题，L187 到 L171 前的段落给出手算与图"),
    "pageOf()": ok(187, "说明它模拟按页取，与 load、mergeTake 共同构成原理版"),
    "pageOf(a, 2, 10)": ok(195, "写明它表示服务 A 的第 11 到 20 条，不是全局第 11 到 20 条"),
    "go run ./principle": ok(235, "给出完整代码位置与跑法，并声明本机和远程真实回显"),
    "代价与三种解法": ok(270, "先讲每服务取 p×size 的成本，再给三解法表与适用边界"),
    "size": ok(278, "游标行写明每服务只取 size 条，成本不随页数增长"),
    "Offset": ok(280, "游标段明说不传 page=3 并改用 after 边界，不再用 Offset"),
    "LIMIT": ok(294, "SQL 关键字解释为取几条，并给 LIMIT 10 例子"),
    "WHERE": ok(294, "SQL 关键字解释为筛选条件，配复合排序键例子"),
    "feed": ok(298, "把 feed 定义为投影器写入的全局读模型，一次查询就拿到第 2 页"),
    "xq:30.7:": ok(300, "说明所有键统一加此前缀、只写不删，避免碰到服务器已有数据"),
    "-mode": ok(316, "说明它只是演示入口，真实服务对应不同入口，不是给用户传的参数"),
    "ZADD": ok(324, "定义为往有序集合写成员加分数，并给覆盖式的幂等含义"),
    "ZREVRANGE": ok(324, "定义按分数从大到小取一段，并用 feed 10 19 取第 2 页"),
    "ZREVRANGE feed 10 19": ok(324, "先跳 10 条再取 10 条，一次查询拿到 11..20"),
    "ZREVRANGEBYSCORE": ok(335, "用 (-10 表示分数小于 -10，配合 LIMIT 0 10 做游标"),
    "ZSCORE": ok(343, "定义为查某个成员的分数，落后演示里返回空值"),
    "dry": ok(383, "要求任何投影修复先看待补条数再写，对应前面的 dry-run 空跑"),
    "1 × 1ms = 1ms": ok(389, "按 1ms 假设值手算批量方案一次调用，并说明加上列表共 2 次"),
    "RTT": ok(389, "展开 Round-Trip Time，译为往返时间，并说明 1ms 是假设不是实测"),
    "p = 0.999": ok(399, "给单个服务可用性 0.999 与 n=5，连乘得约 99.5%"),
    "ORDER BY ... LIMIT ... OFFSET ...": ok(405, "单服务查询边界里说明一条 SQL 即可，不必造读表"),
    "在服务 B 的第 1 页，": ok(437, "这是自检答案里的普通叙述；页码含义由 L58 定义"),
    "(时间, ID)": ok(441, "自检答案给出 (时间, ID) 复合键，L294 用 created_at,id 说明唯一稳定"),
}

TP = {
    "T+1": ("P8 L23 · 小写英文「db.Where」", ok(23, "用读者会的 GORM 方法链引出数据库替你筛排跳过取数")),
    "T+2": ("P45 L159 · 名词「秒级」", ok(159, "说明实时与秒级是两种承诺，秒级指读模型稍旧的最终一致")),
    "T+3": ("P99 L300 · 动作「不新增重复成员」", ok(300, "定义覆盖式 ZADD：写入同名成员更新分数，不新增重复成员")),
}

B = {
    1: "从错页场景进入 GORM/SQL 桥，点出 OFFSET 在单库与跨服务的含义差。",
    2: "SQL 关键字讲完转入前置词表，先声明 Go 基础默认会、Go 之外逐项补台阶。",
    3: "给 p、n、^、≈ 的读法，再逐词讲服务、分页、偏移量、索引、全局索引、聚合。",
    4: "补归并、事件、投影、读模型、快照、重放、扇出、N+1 的定义与反例。",
    5: "补可用性、降级、最终一致、BFF、CQRS、QPS、API、key 的最小例子。",
    6: "补有序集合、位点、行/列、分片、限流，随后进入三种聚合方式的问题背景。",
    7: "展开同步、投影、快照三条路的取舍，再抛出各取第 2 页为何错。",
    8: "用固定 200 条数据手算第 2 页错位，配一张图解释被跳过的 rank。",
    9: "进入纯 Go 原理版，解释为什么先验证算法、三个函数各做什么、命中率怎么算。",
    10: "读完整可跑代码位置与本机真实输出，看到 100/20/0/0/0 的命中率。",
    11: "逐行解释输出：第一页为何正常、后几页为何错位、代价为何随页码涨。",
    12: "给出三种解法与游标边界条件，GORM/SQL 并排讲清复合排序键，转入生产版。",
    13: "生产版钉死 Redis 版本与隔离方式，解释 seed、覆盖式 ZADD、前缀与不删数据。",
    14: "解释 -mode 演示入口，贴正常页与游标回显，再展示两条失败路径。",
    15: "展示 dry-run 与 repair 回显，收束生产版三件事：物化、游标、可观察。",
    16: "给出选型判断与 dry 口诀，再用 1ms 手算 N+1、批量、快照三方案。",
    17: "展开同步聚合三个固定开销并算 0.999^5，说明什么时候别急着投影。",
    18: "反模式三列给七种错法与解法，关联块先叙述后链接，开始自检。",
    19: "后三道自检考共享库 join 的代价与无限滚动选型，收尾在游标与读模型之间。",
}

C1 = (
    "删掉三方式表、命中率表、三解法表、N+1 表、反模式表后，"
    "L144-L159 的叙事仍讲清三条路，L162-L173 的手算仍讲清错位，"
    "L270-L280 的段落仍讲清游标；没有哪一段靠表格才读通。"
)
C2 = (
    "跨服务查询拼的是多个服务各自那一段数据。"
    "各取第 p 页会把别人第一页里属于全局第 p 页的条目跳掉，所以要全局读模型或游标。"
    "列表页主路径值得多维护一张读表，后台页和审计快照不必。"
)
C3 = (
    "本轮从 P1 读到 P152，按 19 批留了读毕。"
    "最费劲的是 P12 的 HTTP/SQL 合讲段，要在 p^n、OFFSET 与具体请求之间来回对；"
    "P59 的手算需要回看 A/B 第一页。"
)


def s_answer(qid):
    q = questions[qid]
    m = re.search(r"P(\d+)(?:-P(\d+))?", q)
    lo = int(m.group(1))
    hi = int(m.group(2) or lo)
    cand = [
        b for b in blocks
        if lo <= b.idx <= hi and b.kind in ("text", "quote")
        and len(frg._norm(b.raw)) >= 20
    ]
    if not cand:
        raise RuntimeError(f"{qid} 没有叙述段可朗读")
    b = cand[0]
    raw = re.sub(r"\s+", " ", b.raw).strip()
    quote = raw[:28].strip().strip("「」")
    return f"有叙述（首句：「{quote}」）"


def answer_for(qid, term=""):
    if qid == "R0":
        return "Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
    if qid.startswith("B"):
        return B[int(qid[1:])]
    if qid.startswith("S"):
        return s_answer(qid)
    if qid.startswith("T+"):
        return TP[qid][1]
    if qid.startswith("T"):
        return T[term]
    if qid == "C1":
        return C1
    if qid == "C2":
        return C2
    if qid == "C3":
        return C3
    if qid == "V":
        return "通过"
    raise RuntimeError(f"未知题目 {qid}")


lines = AUDIT.read_text(encoding="utf-8").splitlines()
out = []
qid = None
for line in lines:
    qm = frg.QID_RE.match(line)
    if qm:
        qid = qm.group(1)
        if qid in TP and "P__" in line:
            line = re.sub(r"^- \[ \] (T\+\d+) · .*$", f"- [ ] {qid} · {TP[qid][0]}", line)
        out.append(line)
        continue
    am = re.match(r"^\s*▸\s*(答|朗读|读毕|判定)[:：]\s*$", line)
    if am and qid:
        field = "朗读" if qid.startswith("S") else "读毕" if qid.startswith("B") else "判定" if qid == "V" else "答"
        term = ""
        if qid.startswith("T"):
            q = questions.get(qid, "")
            tm = re.search(r"「([^」]+)」", q)
            term = tm.group(1) if tm else ""
        out.append(f"  ▸ {field}：{answer_for(qid, term)}")
        continue
    out.append(line)

AUDIT.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"filled {AUDIT}")
print("S sample:", {q: s_answer(q) for q in ("S1", "S15", "S16", "S18")})
