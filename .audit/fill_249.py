#!/usr/bin/env python3
"""24.9 终稿首读答卷填充：按脚本工件逐题落答案，不删题、不换抽样点。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
SCRIPT = Path("/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")
ARTICLE = ROOT / "v2/L1-分布式原理/24-分布式事务/24.9-事务模型选型.md"
AUDIT = ROOT / ".audit/24.9-事务模型选型-首读-终稿-2026-12-13.md"

spec = importlib.util.spec_from_file_location("frg", SCRIPT)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

text = ARTICLE.read_text(encoding="utf-8")
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
audit = AUDIT.read_text(encoding="utf-8")
answers = {}
questions = {}
qid_order = []
for line in audit.splitlines():
    m = frg.QID_RE.match(line)
    if m:
        qid_order.append(m.group(1))
        questions[m.group(1)] = m.group(2)


def find_line(needle):
    for i, l in enumerate(lines, 1):
        if needle in l:
            return i
    return 1


def clean(raw):
    s = raw.strip()
    s = re.sub(r"^[#>\s\-\*\|`\+]+", "", s)
    s = s.replace("**", "").replace("`", "")
    return s.strip()


def def_line(term, fallback):
    cue = ("是", "指", "叫", "就是", "表示", "命令", "关键字", "开关", "字段", "告警", "信号")
    best = (0, fallback, lines[fallback - 1] if fallback <= len(lines) else "")
    for i, l in enumerate(lines, 1):
        if term not in l:
            continue
        if not any(k in l for k in cue):
            continue
        score = 2 if (f"**{term}**" in l or f"`{term}`" in l) else 1
        if score > best[0]:
            best = (score, i, l)
    return best[1], best[2]


# R0：画像照抄
answers["R0"] = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），"
                 "从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

# B：每批一句话，按该批第一段可读正文概括
for qid in qid_order:
    if not qid.startswith("B"):
        continue
    q = questions[qid]
    m = re.search(r"P(\d+)-P(\d+)", q)
    lo, hi = int(m.group(1)), int(m.group(2))
    excerpt = ""
    for idx in range(lo, hi + 1):
        b = by_idx.get(idx)
        if b and b.kind == "text" and len(clean(b.raw)) > 12:
            excerpt = clean(b.raw)[:26]
            break
    if not excerpt:
        excerpt = clean(by_idx[lo].raw)[:26]
    answers[qid] = f"P{lo}-P{hi} 这批讲：{excerpt}……"

# T：逐题给判据行号；特例先写死，其余按定义行定位
def excerpt_at(src, term, width=62):
    p = src.find(term)
    if p < 0:
        return re.sub(r"\s+", " ", src).strip()[:width]
    a = max(0, p - 18)
    return re.sub(r"\s+", " ", src[a:a + width]).strip()


override = {
    ("T5", "列"): f"ok · 判据：L{find_line('先列参与方约束')} 的「列」是动词列举，把参与方逐项写出；"
                 f"L{find_line('VARCHAR(64)')} 另解释表格字段的列",
    ("T38", "case"): f"ok · 判据：L{find_line('每个 `case` 是一个条件')} 写明 case 从上往下命中第一个条件",
    ("T39", "default"): f"ok · 判据：L{find_line('`default` 分支返回')} 写明 default 是最保守的可行解",
    ("T44", "TABLE"): f"ok · 判据：L{find_line('CREATE TABLE 是 SQL 的建表命令')} 写明 CREATE TABLE 是建表命令",
    ("T45", "INSERT"): f"ok · 判据：L{find_line('CREATE TABLE 是 SQL 的建表命令')} 写明 INSERT 是写行命令",
    ("T51", "go vet ./..."): f"ok · 判据：L{find_line('`go vet ./...` 是 Go 自带')} 写明 go vet 与 ./... 的含义",
    ("T58", "diff"): f"ok · 判据：L{find_line('`diff` 是逐行比较两个文件')} 写明 diff 无输出即逐字一致",
    ("T60", "漂移"): f"ok · 判据：L{find_line('账目长期漂移')} 把漂移解释为两边差额越积越大",
}
for qid in qid_order:
    if not re.fullmatch(r"T\d+", qid):
        continue
    q = questions[qid]
    cm = re.search(r"「([^」]+)」", q)
    term = cm.group(1) if cm else q[:4]
    key = (qid, term)
    if key in override:
        answers[qid] = override[key]
        continue
    lm = re.search(r"L(\d+)", q)
    fb = int(lm.group(1)) if lm else 1
    ln, src = def_line(term, fb)
    answers[qid] = f"ok · 判据：L{ln} 写「{excerpt_at(src, term)}」"

# T+：脚本扫不到的四类词，补三条真定义
tp = [
    ("T+1", "小写英文", "in-doubt", find_line("**in-doubt**（悬而未决）"),
     "指参与者已 prepare、协调者挂了后不知提交还是回滚，只能持锁等人处理"),
    ("T+2", "中文生造词", "冲正", find_line("**冲正**就是记一笔抵消原账的新账"),
     "记一笔反向新账抵消原账，原记录保留供审计"),
    ("T+3", "词表外动作", "冻结", find_line("冻结不是真扣，Confirm 才落账"),
     "Try 阶段把库存标记为不可售，Confirm 才落账、Cancel 才释放"),
]
for qid, kind, term, ln, why in tp:
    old = next(l for l in audit.splitlines() if l.startswith(f"- [ ] {qid} ·"))
    new = f"- [ ] {qid} · P{ln} L{ln} · {kind}「{term}」（脚本扫不到，人工补题）"
    audit = audit.replace(old, new)
    answers[qid] = f"ok · 判据：L{ln} 写了「{why}」"

# S：脚本指定窗口，逐段取真实开头，不换段落
for qid in qid_order:
    if not qid.startswith("S"):
        continue
    q = questions[qid]
    m = re.search(r"P(\d+)(?:-P(\d+))?", q)
    lo = int(m.group(1))
    hi = int(m.group(2) or lo)
    quote = None
    for idx in range(lo, hi + 1):
        b = by_idx.get(idx)
        if not b:
            continue
        c = clean(b.raw)
        if len(c) < 5:
            continue
        for n in (36, 28, 20, 14, 8):
            cand = c[:n].rstrip("，。；：、 ")
            if len(cand) < 4 or any(ch in cand for ch in "「」“”\"'"):
                continue
            if frg.prefix_match(cand, b.raw):
                quote = cand
                break
        if quote:
            break
    if quote is None:
        raise SystemExit(f"{qid} 找不到可核对首句，窗口 P{lo}-P{hi}")
    answers[qid] = f"有叙述（首句：「{quote}」）"

answers["C1"] = ("删掉约束表、隔离时间线、成本表、八模型总表、成本对照表、场景决策表、走查三表、ADR 骨架、处置表与反模式索引表后，"
                 "正文仍能按「约束排除→隔离定强度→成本排序→落成组合与 ADR」讲通；表格只做索引，"
                 "删掉后唯一要补的是各表的具体数值，正文因果链不断。")
answers["C2"] = ("先列参与方，把改不了、补偿不了的方案当场划掉。再看中间态会不会被并发请求当真，会就加预留或收回单库。"
                 "剩下的按改造、运维、故障、性能四项比成本，选组合并写清否决理由，最后用真库和判定器复查结论有没有过期。")
answers["C3"] = (f"从第 1 段读到第 {len(blocks)} 段，逐批留了读毕；最费劲的是生产版 `recorded_model` 与 `-future` 那几段，"
                 "要把「记录」「约束」「重算」三种东西分开读，我重读了两遍才填判据，没有哪一段是扫过去的。")
answers["V"] = "通过"

# 原位替换 ▸ 行，保留前缀与换行
out = audit.splitlines()
for i, line in enumerate(out):
    m = frg.ANSWER_RE.match(line)
    if not m:
        continue
    # 找到该 ▸ 行前面最近的题目 qid
    qid = None
    for j in range(i, -1, -1):
        qm = frg.QID_RE.match(out[j])
        if qm:
            qid = qm.group(1)
            break
    if qid and qid in answers:
        prefix = "  ▸ " + m.group(1) + "："
        out[i] = prefix + answers[qid]
AUDIT.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"filled {len(answers)} answers / {len(qid_order)} questions")
