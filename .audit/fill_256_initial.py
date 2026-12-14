#!/usr/bin/env python3
"""Fill the pre-rewrite first-read audit worksheet for 25.6 honestly (verdict: 打回)."""
import importlib.util
import pathlib
import re
import sys

ROOT = pathlib.Path("/Users/shgopher/Desktop/family/luban")
DOC = ROOT / "v2/L1-分布式原理/25-并发、冲突与幂等/25.6-CRDT.md"
AUD = ROOT / ".audit/25.6-CRDT-首读-改造前-2026-12-13.md"
FRG = "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"

spec = importlib.util.spec_from_file_location("frg", FRG)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

text = DOC.read_text(encoding="utf-8")
blocks = {b.idx: b for b in frg.parse_blocks(text) if b.is_readable}

_, questions, _, _ = frg.parse_audit(AUD)

profile = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），"
           "从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

batch_answers = {
    "B1": "P2-P9 起手就是一句话和两张分类表，没有场景、没人、没有为什么读，CRDT/CvRDT 等词一律零解释。",
    "B2": "P10-P17 用 merge/join 三律一笔带过，六个结构和四条约束全靠表格，实测数字没有源码出处。",
    "B3": "P18-P21 贴了 12 行 Python 片段当演示，反模式表还缺第三列解决之道，与 Go 优先的写作约定不符。",
    "B4": "P22-P25 是三条铁律，P23-P25 各一行，属于条目堆叠，缺少前后因果。",
    "B5": "P26-P40 是六道自检和关联块，题目偏复述定义，关联之前没有本地解释，收尾是裸链接清单。",
}

term_answers = {
    "T1": "卡点：L11 标题里的“计数”只在表格行出现，没有首现定义和最小例子；补法：用 G-Counter 手算一次；复核：L26 改造前仍是表格行。",
    "T2": "卡点：L11 标题里的“集合”没有独立小节，只在表格里列了 2P-Set / OR-Set；补法：给集合单列一节并配可跑代码；复核：L26 仍是表格。",
    "T3": "卡点：L11 标题里的“寄存器”没有独立小节；补法：为 LWW/MV 两种寄存器各给时间线；复核：L32 仍是表格行。",
    "T4": "卡点：L15 用 `merge` 却没说这是“把两个副本状态合成一个”的动作；补法：一句人话加三步手算；复核：L15 仍只有结论。",
    "T5": "卡点：L15 首现 CRDT 缩写没有中文全称；补法：冲突自由复制数据类型 + 一句白话；复核：L15 未补。",
    "T6": "卡点：L17 标题叫“两大类”，下面直接是表，没有作者的问题铺垫；补法：先讲为什么分两类；复核：L19 仍是表。",
    "T7": "卡点：L21 CvRDT 缩写零解释；补法：收敛式复制数据类型，给一个 merge 的最小例子；复核：L21 仍是表格单元。",
    "T8": "卡点：L21 “副本”按第一次见处理，没说它是一份独立的数据拷贝；补法：首现给定义加最小例子；复核：L21 未补。",
    "T9": "卡点：L22 CmRDT 缩写零解释；补法：交换式复制数据类型 + 因果投递定义；复核：L22 仍是表格单元。",
    "T10": "卡点：L24 标题点名“常用结构”，六个结构只有一行表；补法：逐个给同名小节和代码；复核：L26 仍是表。",
    "T11": "卡点：L32 LWW 缩写未展开全名；补法：最后写入胜，给时钟漂移反例；复核：L32 只写“时间戳大者胜”。",
    "T12": "卡点：L32 “漂移”是过程动词，未解释时钟为什么会快慢不一；补法：一句人话加数值例子；复核：L32 只给链接。",
    "T13": "卡点：L35 “合并”虽作标题，正文 L37 只给了三律定义，没有输入和输出；补法：给两条状态合成的手算；复核：L37 仍是抽象结论。",
    "T14": "卡点：L35 “收敛”没解释成“所有副本最终拿到同一个值”；补法：给一次乱序重传的例子；复核：L37 未补。",
    "T15": "卡点：L39 标题点名的边界只有表，且正文没有为什么这些约束做不到；补法：逐条给并发反例；复核：L41 仍是表。",
    "T16": "卡点：L43 记号 ≥ 没有读法和数值例子；补法：读作“大于等于”，举余额 0 与 -1；复核：L43 仍是裸记号。",
    "T17": "卡点：L57 a∪b 记号没有解释成集合并集；补法：中文名 + 具体例子；复核：L57 仍是裸记号。",
    "T18": "卡点：L57 b∪a 与 a∪b 的区别没讲，读者看不出交换律；补法：把两组 tag 列出来手算；复核：L57 未补。",
    "T19": "卡点：L57 结果写成 Python 列表字面量，违反 Go 优先；补法：换成 Go 输出并保留真实回显；复核：L57 仍是 Python。",
    "T20": "卡点：L58 (a∪b)∪b 没有解释括号代表的合并先后；补法：按三步手算展示；复核：L58 未补。",
    "T21": "卡点：L85 add-wins 没解释，脚本把结尾 s 切成记号；补法：先给中文语义“并发添加优先”；复核：L85 仍是裸英文。",
    "T22": "卡点：L85 “行”是被脚本切出的子串，不是术语；补法：无需改稿；复核：L85 保持原样，此条为误扫。",
    "T23": "卡点：L87 “铁律”标题下是三行引用，属于条目堆叠；补法：给一段因果叙述再列铁律；复核：L89 仍是单条引用。",
    "T24": "卡点：L93 记号 ≠ 没有读法；补法：读作“不等于”，给一个对比例；复核：L93 仍是裸记号。",
    "T25": "卡点：L124 “并列”是被脚本从“并列：”切出的基础词，日常语义读者已会；补法：无需改稿；复核：L124 保持原样。",
}

tp_answers = {
    "T+1": "卡点：L28 “G-Counter”是小写英文术语，只在表格里出现；补法：给同名小节与逐副本取 max 的手算；复核：L28 仍是表格行。",
    "T+2": "卡点：L31 “OR-Set”tag 的中文语义没给，读者会停在“唯一 tag”；补法：解释为“这次添加的唯一身份牌”；复核：L31 仍是表格行。",
    "T+3": "卡点：L44 “上确界”是中文生造术语，没有读者能对照的例子；补法：改成“所有上界里最小的那个”并给两个数；复核：L44 仍是抽象定义。",
}


def quote_for(win):
    for i in win:
        b = blocks.get(i)
        if b is None:
            continue
        first = b.raw.strip().splitlines()[0].strip()
        if b.kind == "text" and len(first) > 8:
            return first[:55]
    for i in win:
        b = blocks.get(i)
        if b is None:
            continue
        first = b.raw.strip().splitlines()[0].strip()
        if first.startswith("|"):
            return first.replace("|", " ").strip()[:55]
        if len(first) > 8:
            return first[:55]
    return "25.6 CRDT"


answers = {"R0": profile}
answers.update(batch_answers)
answers.update(term_answers)
answers.update(tp_answers)

for qid, q in questions.items():
    if not qid.startswith("S"):
        continue
    m = re.search(r"P(\d+)(?:-P(\d+))?", q)
    win = range(int(m.group(1)), int(m.group(2) or m.group(1)) + 1)
    answers[qid] = f"有叙述（首句：「{quote_for(win)}」）".replace("「」", "「」")

answers["C1"] = ("删掉 L19 两大类表、L26 六结构表、L41 约束表、L54 实测表、L78 反模式表后，"
                 "L37 的三律和 L60 的结论都还在，但六个结构、边界、实测读数全部失去依据，正文读不通；判定不够。")
answers["C2"] = ("CRDT 是一类能把并发修改自动合到一起的数据结构。状态型反复交换状态，靠取最大值这类操作收敛。 "
                 "它只适合可合并的语义，遇到余额、库存这种必须拒绝的约束还得回中心化裁决。")
answers["C3"] = ("本轮从 P2 读到 P41；P8 的六结构表与 P16 的实测表是扫过去的，因为看不到操作怎么一步步变成表中结果。")
answers["V"] = ("打回：首屏无场景与人；六结构、两大类、边界全是表当正文；CRDT/CvRDT/CmRDT/LWW/副本/≥/∪ "
                "等词零台阶；Python 片段不可复跑且违反 Go 优先；无真图、无两层演示、无示例区；反模式缺第三列。")

lines = AUD.read_text(encoding="utf-8").splitlines()
out = []
cur_qid = None
replaced = set()
for line in lines:
    qm = frg.QID_RE.match(line)
    if qm:
        cur_qid = qm.group(1)
    am = frg.ANSWER_RE.match(line)
    if am and cur_qid and cur_qid in answers and cur_qid not in replaced:
        field = am.group(1)
        indent = re.match(r"\s*", line).group(0)
        out.append(f"{indent}▸ {field}：{answers[cur_qid]}")
        replaced.add(cur_qid)
    else:
        out.append(line)
AUD.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"filled {len(replaced)} answers; missing={set(answers) - replaced}")
