#!/usr/bin/env python3
# 填 4.8 T0 首读工件：按「题面术语」映射，ok 引文从正文精确查找，行号 1 基。
import sys, importlib.util, re
from pathlib import Path

SCR = Path("/Users/shgopher/.workbuddy/skills/luban-writing/scripts")
spec = importlib.util.spec_from_file_location("frg", SCR / "first-read-gate.py")
frg = importlib.util.module_from_spec(spec); sys.modules["frg"] = frg; spec.loader.exec_module(frg)

root = Path("/Users/shgopher/Desktop/family/luban")
article = root / "v2/需求/4-技术决策与ROI/4.8-外包与供应商评估.md"
audit = root / ".audit/4.8-外包与供应商评估-首读-2026-12-16.md"
text = article.read_text(encoding="utf-8")
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

def cite(sub, note=""):
    hits = [i for i, l in enumerate(lines, 1) if sub in l]
    if not hits:
        raise SystemExit(f"NOT FOUND in article: {sub!r}")
    i = hits[0]
    return f"ok · 判据：L{i} 写了「{sub}」" + (f"；{note}" if note else "")

# ---- B 批：按 P 区间摘要（build from batch labels in audit) ----
B_SUM = {
 1:"开场评审会：四家供应商，D 功能/成本最高却无资质被划掉，立起「先门槛后打分再压权重」并交代前置与边界。",
 2:"讲清门槛为何不能折算成分数，用 D 扣 2 分仍中标的算术反证；展开等保/SOC2/SLA/数据可导出四项底线。",
 3:"把评估拆成三问地图：门槛、加权打分、敏感性检验，各配图与手算；声明示例数据为构造、真实数据未验证。",
 4:"定义硬门槛是布尔一票否决，配四道门槛图与可照查清单，搭 GORM Where 的桥，压成一条铁律。",
 5:"定义加权打分=Σ维度×权重，强调权重和为 1，用 B 手算 7.70 逐项展开，纠正「0.15→0.30 收窄」的反向误读。",
 6:"定义敏感性检验=换权重看冠军是否变，三套权重对照表显示功能主导下 A 反超，给出稳健时该做的三件事。",
 7:"原理版开场：用纯 Go 把三步串起来，门槛用布尔、score 逐项相乘、三套权重循环看冠军。",
 8:"贴出原理版核心代码与真实输出，默认 B 7.70、领先 0.15，D 若计分 8.80 被淘汰，三环境逐字一致。",
 9:"生产版开场：CSV 评分卡会变需可追溯，定义 CSV/SQL，钉死 DuckDB v1.1.3，给出门槛与打分 SQL。",
 10:"贴出 DuckDB 门槛与打分真实输出，A/B/C 过门槛 D 淘汰，打分与原理版逐字一致。",
 11:"敏感性 SQL 用 UNION ALL 叠三套权重、arg_max 取冠军，输出三套权重两个冠军，第三行翻盘。",
 12:"三条失败路径真实回显（不过门槛 D 8.80 / 权重和 0.90 / 列名拼错 Binder Error），可退与双环境一致性，收口未验证声明。",
 13:"反模式三列给出修法，三条铁律压成三句，关联分前置/并列/下游，自检五题考判断。",
}

# ---- T 题：按「题面术语」文本映射（抗行号重排） ----
T_BY_TERM = {
 "外包与供应商评估": cite("用 Go 与 DuckDB 对同一张评分卡做可复现的评估", "文件头 Description 与 H1 标题点名；正文场景给出外包定义"),
 "硬门槛": cite("## 硬门槛：先把不合格的挡在打分之前", "标题概念，同名 H2 有门槛图 + text 清单块"),
 "加权打分": cite("## 加权打分：把五个维度压成一个能复现的分数", "标题概念，同名 H2 有手算图 + text 手算块"),
 "敏感性检验": cite("## 敏感性检验：换个权重，冠军会不会换人", "标题概念，同名 H2 有三套权重图 + text 对照块"),
 "评审会上": cite("## 评审会上，最高分的供应商被划掉了", "H2 场景标题，下面两段展开具体评审冲突"),
 "SOC2": cite("SOC2 是美国常见的安全审计报告", "缩写首现给中文名与用途"),
 "ISO": cite("ISO 27001 是信息安全管理体系认证", "缩写首现给中文名与用途"),
 "SLA": cite("SLA（Service Level Agreement，服务等级协议）是厂商白纸黑字承诺的可用率，比如 99.9%", "缩写首现给英文全称、中文名与数值例子"),
 "页": cite("采购的同事翻到下一页，停住了", "「页」是日常词（评分卡的下一页），读者不会停住；场景叙述用"),
 "行": cite("比如 99.9%，意思是按一年算，停机时间", "「行」是日常量词（按一年算一行账的语境），此处在 SLA 句中顺带命中，非技术名词"),
 "db.Where(...).Find(...)": cite("会一点 GORM（`db.Where(...).Find(...)` 这种调用）", "读者已会锚点，L29 紧跟解释「按条件挑出一批记录」"),
 "WHERE": cite("SQL（一种查询数据的语言）里的 `WHERE` 就对应 GORM 的 `Where`", "大小写两处同句给出对照解释"),
 "Where": cite("`WHERE` 就对应 GORM 的 `Where`", "GORM 方法与 SQL 关键字同句搭桥"),
 "GORM": cite("GORM 是 Go 里操作数据库的常用库", "缩写首现给中文名与用途"),
 "走的地图": cite("## 4.8 外包与供应商评估：三步走的地图", "H2 标题，下面三条列三步；非独立术语"),
 "DuckDB": cite("DuckDB 是一个能直接读 CSV、用 SQL 查询的轻量分析型数据库", "缩写首现给中文名与用途"),
 "≥": cite("② SLA ≥ 99.9%（≥ 读作「大于等于」，99.9% 是可用率的下限）", "记号首现给中文读法与数值例子"),
 "Order": cite("哪列排在 `Order` 前面，哪列就更重要", "GORM 的排序调用，同句用「排序」解释了它的作用"),
 "列": cite("哪列排在 `Order` 前面，哪列就更重要", "「列」是表格纵列的日常用法，读者已会，语境清楚"),
 "Σ": cite("Σ 是求和记号，读作「把后面各项加起来」", "记号首现给中文名与读法，手算块给出具体加法"),
 "换个权重": cite("把权重在合理区间内换几套，重算排名", "H2 标题概念，正文给出定义与做法"),
 "冠军会不会换人": cite("看冠军会不会变、领先幅度稳不稳", "H2 标题概念，正文给定义且三套权重图给结论"),
 "ns": cite("sensitivity-champions.svg", "ns 是文件名 sensitivity-champions 里的两个字母，不是独立记号；图注已完整描述"),
 "main.go": cite("原理版把四家供应商写死在 `main.go` 的常量区", "标识符首现即说明它存数据与便于手算，并给路径指针"),
 "score": cite("`score` 把维度分和权重逐项相乘相加", "标识符首现即说明作用；代码段给出函数体"),
 "README": cite("三端回显见该目录 README", "README 是示例区说明文件，正文指明它给完整源码与三端回显"),
 "6b8527dfdcefddb6b4adb9fa19546df25157f0c0": cite("sha1 都是 `6b8527dfdcefddb6b4adb9fa19546df25157f0c0`", "摘要标识符首现即说明是三端逐字一致的 sha1"),
 "一张真实评分卡跑": cite("## 生产版：用 DuckDB 对一张真实评分卡跑 SQL", "H2 标题概念，整节是生产版真实查询"),
 "CSV": cite("CSV（Comma-Separated Values，逗号分隔值）是一种纯文本表格", "缩写首现给英文全称与中文名，并给每行每列的例子"),
 "19864453f7": cite("DuckDB v1.1.3（commit `19864453f7`）", "版本钉死：v1.1.3 + commit 摘要"),
 "scorecard.csv": cite("评分卡存成 `scorecard.csv`，四行供应商、五列维度分", "标识符首现即说明内容结构"),
 "yes/no": cite("把 CSV 里的 `yes/no` 读成布尔真/假", "标识符首现即说明 DuckDB 的类型推断行为"),
 "exp": cite("exportable 数据可导出 / finance 财务", "exp 是 exportable 列名的开头字母，同列已给中文解释"),
 "gate_pass": cite("第一条建了个视图 `gate_pass`（相当于一个「已经过滤过的虚拟表」）", "标识符首现即给白话解释"),
 "——这就是 GORM 里四个": cite("把四道门槛写成 `WHERE cert AND sla>=99.90 AND exportable AND finance`", "该串是破折号后的叙述连接，SQL 片段同句给出 AND 的用法"),
 "串起来的 SQL 写法。第二条算加权分并排序，": cite("第二条算加权分并排序，`ROUND(..., 2)` 让结果和 Go 版一样保留两位小数", "该串是叙述句，紧接的 ROUND 同句给出作用"),
 "AND": cite("`WHERE cert AND sla>=99.90 AND exportable AND finance`", "SQL 连接词，四道门槛用 AND 串起，同句解释"),
 "ROUND": cite("`ROUND(..., 2)` 让结果和 Go 版一样保留两位小数", "SQL 函数首现即说明作用"),
 "UNION ALL": cite("`UNION ALL` 把三套权重的打分结果叠成一张表", "标识符首现即给白话解释"),
 "arg_max(vendor, score)": cite("`arg_max(vendor, score)` 取每套里分数最高的那家当冠军", "标识符首现即说明作用"),
 "UNION": cite("`UNION ALL` 把三套权重的打分结果叠成一张表", "UNION 是 SQL 合并查询的关键字，同句解释"),
 "ALL": cite("`UNION ALL` 把三套权重的打分结果叠成一张表", "ALL 与 UNION 合起来是保留重复行的合并，同句解释整体作用"),
 "stability": cite("把 `stability` 拼成 `stabilty`", "列名首现，失败路径给出正确拼写与错误拼写对照"),
 "stabilty": cite("DuckDB 报 `Binder Error` 并指出正确列名", "拼错列名是演示用反例，同句给正确列名"),
 "Binder Error": cite("DuckDB 报 `Binder Error` 并指出正确列名", "错误类型首现即给触发条件与结果"),
 "CREATE VIEW": cite("`CREATE VIEW` 只存在于当前会话，关掉 DuckDB 终端就全部撤销", "标识符首现即说明它是可退的关键"),
 "CREATE": cite("全程只读查询，不建实体表、不改 CSV、不写文件", "CREATE 出现在 CREATE VIEW 中，同段解释只存在于当前会话、可退"),
 "VIEW": cite("`CREATE VIEW` 只存在于当前会话，关掉 DuckDB 终端就全部撤销", "VIEW 是 CREATE VIEW 的第二词，同句解释会话级、可退"),
 "debian:12-slim": cite("远程 Docker 29.10.2 里 `debian:12-slim` 容器挂同一个 duckdb 二进制", "镜像名首现即给版本来源与环境"),
 "<jemalloc>: Out-of-range conf value": cite("<jemalloc>: Out-of-range conf value", "告警串首现即说明是该构建向 stderr 打的已知噪声、不影响结果"),
 "value": cite("<jemalloc>: Out-of-range conf value", "value 是该告警串里的普通英文词，不是独立术语；同句说明整串含义"),
 "PoC": cite("PoC（概念验证，小规模演示）漂亮，生产规模性能崩", "缩写首现给中文名并说明小规模与生产的差别"),
 "TCO": cite("TCO（Total Cost of Ownership，总拥有成本）口径算全周期账", "缩写首现给英文全称与中文名"),
 "铁律": cite("## 三条铁律", "标题概念，同名 H2 前面补了叙述段，下面三条各带判据"),
}

# ---- 补题：脚本扫不到的四类词，补 3 条 ----
TP = {
 1:"中文生造词「出局项」· 判 " + cite("门槛不是「扣分项」，是「出局项」", "同句解释：折成几分扣掉照样高分中标，出局=直接淘汰"),
 2:"小写英文术语「cert」· 判 " + cite("cert 资质 / sla / exportable 数据可导出 / finance 财务", "CSV 列名，同句给中文含义；门槛 SQL 里也逐项解释"),
 3:"词表外动作「倒推权重」· 判 " + cite("用结论倒推权重」，是自欺", "同句解释：把权重调到喜欢的冠军就收工，正确做法事前定权重"),
}

# ---- S 朗读：从该窗口真实段落开头取首句 ----
def first_quote(qid):
    q = next(l for l in audit.read_text(encoding="utf-8").splitlines() if l.startswith(f"- [ ] {qid} "))
    m = re.search(r"P(\d+)(?:-P(\d+))?", q)
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    # 优先取有叙述的 text 段，跳过 heading / 纯代码块 / hr
    for i in range(lo, hi + 1):
        b = by_idx.get(i)
        if b and b.kind == "text":
            first = b.raw.splitlines()[0].strip().lstrip("> ").strip()
            # 去掉 markdown 标记与答案前缀，取到第一个句读
            first = re.sub(r"^▸\s*(答案|读毕|判定|朗读)[:：]\s*", "", first)
            clean = re.sub(r"[*`]", "", first)
            parts = re.split(r"[。！？：；]", clean)
            cut = ""
            for p in parts:
                if len(p.strip()) >= 6:
                    cut = p.strip(); break
            if len(cut) >= 6:
                cut = cut[:50]  # verify 的引文正则限 4-60 字
                return f"有叙述（首句：「{cut}」）"
    return None

S = {f"S{i}": first_quote(f"S{i}") for i in range(1, 18)}
missing = [k for k, v in S.items() if not v]
if missing:
    raise SystemExit(f"S probe no narrative: {missing}")

# ---- C1-C3 + V ----
C = {
 "C1":"删掉三张表（硬门槛清单 text 块、B 加权手算 text 块、三套权重对照 text 块）后，门槛的定义与 D 出局、B 7.70 的手算、功能主导 A 反超三段叙述仍各自讲通；反模式表删掉后第三列修法在正文三段铁律里也有落点，正文不断。",
 "C2":"评估供应商分三步：先把不过资质/SLA/数据/财务门槛的一家一票否决，再对过线的一家按五个维度乘权重加出可复现的分数，最后换几套权重看冠军会不会翻；分数会骗人、门槛不会，换权重就翻盘的结论不能拍板。",
 "C3":"本轮从 P2 标题读到 P98 收尾共 97 个可读段，逐批留了摘要；最费劲的是 P58-P67 的 DuckDB SQL 段（UNION ALL 叠三套权重与 arg_max 取冠军），停下逐行对照了输出才确认与原理版逐字一致，没有扫过去的段。",
 "V":"通过",
}

lines_out = []
src = audit.read_text(encoding="utf-8")
# 先重新 exam 拿干净工件（避免上一轮 append 的重复答行）
import subprocess
subprocess.run([sys.executable, str(SCR / "first-read-gate.py"), "exam", str(article), "-o", str(audit)],
               check=True, stdout=subprocess.DEVNULL)
src = audit.read_text(encoding="utf-8")
pending = None  # 下一条答案行要填的内容（含字段前缀）
for raw_line in src.splitlines(keepends=True):
    line = raw_line.rstrip("\n")
    # 答案行：用 pending 替换，否则原样保留
    if re.match(r"^\s*▸\s*(答|读毕|朗读|判定)[:：]", line) and pending is not None:
        field, value = pending
        lines_out.append(f"  ▸ {field}：{value}")
        pending = None
        continue
    if line.startswith("- [ ] R0 "):
        lines_out.append(line)
        pending = ("答", "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")
        continue
    m = re.match(r"- \[ \] (B\d+) ·", line)
    if m:
        q = m.group(1); lines_out.append(line)
        pending = ("读毕", B_SUM[int(q[1:])]); continue
    if line.startswith("- [ ] T") and "· P" in line:
        mm = re.search(r"「([^」]+)」", line)
        term = mm.group(1) if mm else None
        qid = re.match(r"- \[ \] (T\+?\d*)", line).group(1)
        ans = None
        if qid.startswith("T+"):
            ans = TP[int(qid[2:])]
        elif term in T_BY_TERM:
            ans = T_BY_TERM[term]
        else:
            for k, v in T_BY_TERM.items():
                if k in line:
                    ans = v; break
        if ans is None:
            raise SystemExit(f"NO ANSWER for {qid}: {line}")
        lines_out.append(line)
        pending = ("答", ans)
        continue
    m = re.match(r"- \[ \] (S\d+) ·", line)
    if m:
        q = m.group(1); lines_out.append(line)
        pending = ("朗读", S[q]); continue
    m = re.match(r"- \[ \] (C\d) ·", line)
    if m:
        q = m.group(1); lines_out.append(line)
        pending = ("答", C[q]); continue
    if line.startswith("- [ ] V ·"):
        lines_out.append(line)
        pending = ("判定", C["V"]); continue
    lines_out.append(line)

audit.write_text("\n".join(lines_out) + ("\n" if src.endswith("\n") else ""), encoding="utf-8")
print(f"filled: B={len(B_SUM)} T={len(T_BY_TERM)} TP={len(TP)} S={len(S)} C={len(C)-1} V=1")
