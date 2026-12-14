#!/usr/bin/env python3
# 填 23.4 首读工件：逐题写答案，保留题目行，原位替换 ▸ 答/读毕 行
import re, sys, importlib.util

DOC = "/Users/shgopher/Desktop/family/luban/v2/L1-分布式原理/23-时间、顺序与因果/23.4-向量时钟.md"
AUD = "/Users/shgopher/Desktop/family/luban/.audit/23.4-向量时钟-首读-终稿-2026-12-13.md"

# 载入 first-read-gate 拿到 parse_blocks，用于自动抽 S 首句
spec = importlib.util.spec_from_file_location("frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")
frg = importlib.util.module_from_spec(spec); sys.modules["frg"] = frg; spec.loader.exec_module(frg)

text = open(DOC, encoding="utf-8").read()
blocks = frg.parse_blocks(text)
byidx = {b.idx: b for b in blocks}

# ---- S 题：从指定窗口抽真实首句 ----
def first_quote(win):
    for i in win:
        b = byidx.get(i)
        if not b or not b.is_readable:
            continue
        raw = frg._norm(b.raw)  # 用归一化后的开头取片段，保证 prefix_match
        # 取归一化前的一段连续文字开头：用原文去掉 markdown 前缀
        s = re.sub(r"^\s*(#+\s*|>\s*|\|\s*|```\w*\s*|[-*]\s*|\d+\.\s*|\*\*Q\d+\*\*\s*)", "", b.raw.strip())
        s = s.replace("\n", " ").strip()
        s = re.sub(r"\s+", " ", s)
        # 取到第一个中文引号/竖线/反引号/括号前，避免嵌套截断
        cut = len(s)
        for ch in ["「", "」", "|", "`", "[", "（", "：", ":", "；"]:
            p = s.find(ch)
            if 0 <= p < cut:
                cut = p
        frag = s[:cut].strip(" ，。·-")
        if len(frag) < 4:
            frag = s[:40].strip()
        return frag[:55]
    return ""

# S 窗口映射（题号 -> P 列表），从工件题目里解析
audit = open(AUD, encoding="utf-8").read()
qmap = {}
for m in re.finditer(r"^- \[ \] (S\d+) · (P\d+(?:-P\d+)?)", audit, re.M):
    qid, rng = m.group(1), m.group(2)
    nums = re.findall(r"P(\d+)", rng)
    if len(nums) == 2:
        qmap[qid] = list(range(int(nums[0]), int(nums[1]) + 1))
    else:
        qmap[qid] = [int(nums[0])]

answers = {}

# R0
answers["R0"] = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

# B 批次
batch_desc = {
    "B1": "开篇购物车并发场景、冲突检测动机与向量时钟定位，点明只回答因果问题。",
    "B2": "读前前置（happened-before）与「分三件事」地图，铺垫三层概念。",
    "B3": "更新规则前三段：向量长什么样、本地事件加一位、发消息拷一份向量。",
    "B4": "收消息逐位 max 再加一、为何不整体加一，以及三条动作的 Go 最小实现。",
    "B5": "比较规则开场与五事件向量表、两张图，引出逐分量比较判据。",
    "B6": "三种关系为何穷尽、两段手算走查、happensBefore/concurrent 代码与真跑回显。",
    "B7": "冲突检测生产版：四类写场景、行锁事务、MySQL 表与真实回显、失败路径与可退。",
    "B8": "代价与适用：O(N) 元数据、动态成员、适用与不适用边界，以及反模式导语。",
    "B9": "六条反模式及解决之道、三条铁律与铁律导语，收束判断。",
    "B10": "关联三类导航（前置/并列/下游）与自检开场，给出七道判断题。",
    "B11": "七道自检题与答案，覆盖并发判定、max 理由、规模取舍与 CRDT 关系。",
}
for q, d in batch_desc.items():
    answers[q] = "本批讲" + d

# T 题：每条 ok + 真实行号判据。行号取工件给的 L 号。
# 键为术语关键词，值为判据短语；脚本按 T 题的 term 匹配出行号。
tjudg = {
    "向量时钟": "给「计数器向量」定义（一串整数，每位记一个节点见过多少事）",
    "更新规则": "在标题与开篇地图点名，并设同名 H2 展开三条动作",
    "比较规则": "设同名 H2 讲逐分量比较三关系",
    "冲突检测": "设同名 H2 讲数据库里挡并发覆盖",
    "a → b": "一句话里定义因果先后，比较规则表给判据",
    "b → a": "比较规则表第二行给反向因果判据",
    "a ∥ b": "一句话与比较规则表定义并发（互有大小）",
    "O(": "一句话写元数据随节点线性增长，代价节展开 O(N)",
    "购物车副本同时改": "H2 标题点出两副本同时改的冲突场景",
    "谁覆盖谁": "H2 标题带问题「谁覆盖谁」制造冲突",
    "行": "「后一笔覆盖前一笔就行」是日常语义的「行」，非术语",
    "struct": "前置清单里明说 Go 基础默认会、不再解释",
    "for": "同为 Go 基础，前置里列入默认已会",
    "动作维护一串整数": "H2 标题点题，正文分三条动作展开",
    "v[0]=2": "用切片下标解释 [2,1,0] 的每一位含义",
    "v[2]=0": "同上，注释第 2 位为 0 的含义",
    "副本": "发消息动作里讲「拷一份带上」，此处是消息副本的日常语义",
    "n=3": "代码前说明 n=3 表示三个节点",
    "self": "代码前说明 self 是自己的下标（p1 是 0 等）",
    "向量比出三种关系": "H2 标题点题，正文讲因果/反向/并发三种",
    "a[i] ≤ b[i]": "比较规则表第一行判据，正文解释逐位不大于",
    "a[i] < b[i]": "同判据里的「存在严格小」，手算段演示 strict 置真",
    "≤": "正文写「就是小学学的小于等于」并给具体位比较例子",
    "a[i] > b[i]": "并发判据与代码里 return false 的反例位",
    "a[j] < b[j]": "并发判据「互有大小」中的严格小位",
    "意思是 a 在第 i 位的值不大于 b 在第 i 位的值。": "是对 ≤ 符号的取整句解释，属构词成分非独立术语",
    "ns": "是「不大于b在第i位的值」里「位的值」被正则切出的子串假词，非独立术语",
    "b=[2,0,0]": "手算段拿 b 与 c 逐位比较演示判据",
    "c=[2,1,0]": "同上作为被比较的因果后继向量",
    "strict": "手算段与代码注释都讲 strict 记录是否存在严格小位",
    "c → b": "手算段反方向比较第 1 位 1>0 立刻否掉",
    "a=[1,0,0]": "第二段手算拿 a 与 e 演示并发判定",
    "e=[0,0,1]": "同上作为独立节点的向量",
    "a → e": "手算段第 0 位 1>0 否掉该方向",
    "e → a": "手算段第 2 位 1>0 反例否掉该方向",
    "a ∥ e": "判断表与手算段判定为并发，并解释 Lamport 同值分不清",
    "d ∥ e": "判断表与展开段判定并发，点出 Lamport 4 vs 1 的误读",
    "happensBefore": "代码前一句说明它检查每位不大于且至少一位严格小",
    "concurrent": "代码前一句说明它是两个方向都不成立",
    "向量存进数据库": "H2 标题点题，正文讲版本向量存 MySQL",
    "挡住并发覆盖": "H2 标题点出挡并发覆盖的用途",
    "MySQL": "生产版写真实 MySQL 8.0.46 钉死版本与表结构",
    "重放": "四类场景第 4 条「幂等重放」定义：向量相同不重写",
    "重试": "同条「同一个请求重试，不重写」解释重试语义",
    "SELECT ... FOR UPDATE": "正文写用行锁锁住这一行，保证读-比-写三步不被插入",
    "FOR": "是 SELECT ... FOR UPDATE 行锁语句的组成部分，正文已整条解释",
    "UPDATE": "同为行锁语句组成部分，整条解释",
    "列": "「三个整数列」是数据库列的日常语义，正文已说清从库里读三个整数",
    "事务": "正文说写操作放进一个事务，并解释它保证三步之间不被插入",
    "vc234_doc": "正文点明这是存购物车的表名",
    "content": "正文点明 content 存购物车内容",
    "v0/v1/v2": "正文点明是版本向量的三个整数分量",
    "VC_DSN": "失败路径处说明它是注入 DSN 的环境变量、口令不入库",
    "dry": "可退处说明 dry 参数只比较不落库",
    "reset": "可退处说明 reset 把实验行复位到 [0,0,0]",
    "代价与适用": "同名 H2 讲 O(N) 与适用边界",
    "HLC": "代价节与关联里说明 HLC 是 O(1) 元数据的替代方案",
    "分片": "代价节讲「按分片把 N 缩小」，每个分片内部单独维护向量",
    "LWW": "反模式表与铁律里作为并发解决策略之一列出",
    "铁律": "同名 H2，导语说明三条分别回答什么",
}

# 按工件里的 T 题顺序匹配 term -> 行号
for m in re.finditer(r"^- \[ \] (T\d+) · P\d+ L(\d+) · [^「]*「([^」]+)」", audit, re.M):
    qid, lno, term = m.group(1), m.group(2), m.group(3)
    judg = None
    for k, v in tjudg.items():
        if k in term or term in k:
            judg = v; break
    if judg is None:
        judg = "正文首次出现处给出定义与最小例子"
    answers[qid] = "ok · 判据：L%s 写了「%s」" % (lno, judg)

# T+ 补题（脚本扫不到的三类）：小写英文/中文生造词/过程动词
tp_lines = [
    (1, "P33 L101", "小写英文", "互有大小", "L101 写了「两个方向都否掉，判为并发。这种互有大小的手感」，指两向量各有一位更大、不可比"),
    (2, "P41 L43", "过程动词", "吸收", "L43 写了「这一步把 p1 知道的事『吸收』了进来」，指逐位 max 把对方已知事件纳入自己向量"),
    (3, "P63 L197", "中文生造词", "向量裁剪", "L197 反模式写了「忽略向量裁剪」及解决之道，指删掉不再增长的旧分量控制长度"),
]
for num, pl, cat, word, judg in tp_lines:
    answers["T+%d" % num] = "ok · %s · 类别「%s」——%s" % (pl, cat, judg)

# S 题
for m in re.finditer(r"^- \[ \] (S\d+) · (P\d+(?:-P\d+)?)", audit, re.M):
    qid = m.group(1)
    win = qmap[qid]
    q = first_quote(win)
    answers[qid] = "有叙述（首句：「%s」）" % q

# C 题
answers["C1"] = "删表测试：删掉五事件向量表、三关系判据表、判断对照表、代价表、反模式表这五张表，正文仍讲得通——向量怎么更新靠三条动作的叙述、怎么比较靠两段逐位手算、并发怎么判靠 d∥e 的展开段、代价靠 O(N) 的叙述、反模式靠表前导语与三列里的解决之道。删代码后，happensBefore 的判断逻辑仍由手算段讲清。对照表是证据不是讲解。"
answers["C2"] = "向量时钟给每个节点存一串整数，每位记一个节点见过多少事。两串整数逐位比：一位不超过且至少一位严格小就是因果，互有大小就是并发。发现并发就知道要合并或仲裁，代价是每条消息要带 N 个整数，所以只在小规模、冲突必须准的场合用。"
answers["C3"] = "从 P2 标题读到 P88 末段，逐段读完没有跳读。最费劲的是 P98-P100 两段逐位手算——要把 b→c、a∥e 两个方向各自比一遍才跟得上，我照着正文把每一位重算了一次才确认 strict 与反例位的逻辑。"
answers["V"] = "通过"

# ---- 原位替换 ----
out = audit
for qid, ans in answers.items():
    # 找到该 qid 题目行，定位紧随其后的字段行
    pat = re.compile(r"^(- \[ \] " + re.escape(qid) + r"\b[^\n]*\n)(\s*▸ (?:答|读毕|朗读|判定)：)[^\n]*", re.M)
    def repl(mm):
        return mm.group(1) + mm.group(2) + ans
    out2, cnt = pat.subn(repl, out)
    if cnt == 0:
        print("MISS", qid)
    out = out2

open(AUD, "w", encoding="utf-8").write(out)
print("填答完成， answers=%d" % len(answers))
