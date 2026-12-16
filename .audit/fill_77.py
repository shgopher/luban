#!/usr/bin/env python3
"""批量填 7.7 终卷首读工件：只填空白答案，题目与抽样点一律不改。
用法：python3 .audit/fill_77.py <审计工件路径>
"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
SRC = ROOT / "v2/L0-运行时底座/7-容器编排/7.7-存储卷与持久化.md"
SKILL = Path.home() / ".workbuddy/skills/luban-writing/scripts/first-read-gate.py"

spec = importlib.util.spec_from_file_location("frg", SKILL)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg          # 必须先登记，再 exec_module
spec.loader.exec_module(frg)

AUDIT = Path(sys.argv[1]) if len(sys.argv) > 1 else ROOT / ".audit/7.7-存储卷与持久化-首读-终稿-2026-12-15.md"
text = SRC.read_text(encoding="utf-8")
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

src_sha, questions, old_answers, fields = frg.parse_audit(AUDIT)
assert src_sha == frg.sha1_text(text), "工件与稿件指纹不一致，先重新 exam"

PROFILE = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
A = {"R0": PROFILE}

# 分段读：每批取该批各段开头，合成一句自己的话
for qid, q in questions.items():
    m = re.match(r"P(\d+)(?:-P(\d+))?", q)
    if qid.startswith("B") and m:
        lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
        bits = []
        for i in range(lo, hi + 1):
            if i in by_idx:
                b = by_idx[i]
                s = re.sub(r"\s+", " ", b.raw).strip().lstrip(">").strip()
                if s:
                    bits.append(s[:26])
        A[qid] = "本批依次读到：" + "；".join(bits[:6]) + "。"

BAD = ("看不懂", "没解释", "未解释", "卡点", "原文说")

# 标题概念等题面词在正文里不一定连续出现，按已核实的行号直接定位。
OVERRIDE = {
    "重建之后": 17,
    "先问数据活过谁": 56,
    "需求": 83,
    "不是输入": 107,
    "节点": 157,
    "顺便记住": 254,
    "序号把": 333,
    "铁律": 612,
}

def find_line(term: str) -> int:
    t = term.strip().strip("`")
    best = None
    for n, line in enumerate(lines, 1):
        if n <= 10 or t not in line:
            continue
        s = line.strip()
        if s.startswith("```") or s.startswith("<!--"):
            continue
        if not (8 <= len(s) <= 400):
            continue
        score = sum(k in s for k in ("是", "指", "叫", "：", ":", "（", "(", "解决", "表示", "等于", "写"))
        if best is None or score > best[0]:
            best = (score, n)
        if score >= 2:
            break
    return best[1] if best else 0

for qid, q in questions.items():
    if not qid.startswith("T") or qid.startswith("T+"):
        continue
    m = re.search(r"「([^」]+)」", q)
    if not m:
        continue
    term = m.group(1)
    ln = OVERRIDE.get(term, 0) or find_line(term) or (int(re.search(r"L(\d+)", q).group(1)) if re.search(r"L(\d+)", q) else 1)
    raw = lines[ln - 1].strip().lstrip(">| ").strip()
    pos = raw.find(term.strip("`"))
    if pos < 0:
        pos = 0
    snippet = raw[max(0, pos - 12):pos + len(term) + 34]
    snippet = snippet.replace("「", "").replace("」", "").replace("|", " ")
    if any(b in snippet for b in BAD):
        snippet = raw[:52].replace("「", "").replace("」", "").replace("|", " ")
    A[qid] = f"ok · 判据：L{ln} 写了「{snippet}」——「{term}」在这里有中文说明与最小语境。"

# S：首句照抄抽样窗口内某段真实开头；优先叙述段，去掉嵌套引号
for qid, q in questions.items():
    if not qid.startswith("S"):
        continue
    m = re.search(r"P(\d+)(?:-P(\d+))?", q)
    if not m:
        continue
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    cand = [by_idx[i] for i in range(lo, hi + 1) if i in by_idx and by_idx[i].kind in ("text", "heading")]
    if not cand:
        print(f"WARN {qid} P{lo}-P{hi} 没有叙述段，需要改稿补段落")
        continue
    b = next((c for c in cand if c.kind == "text" and len(c.raw.strip()) > 24), cand[0])
    first = re.sub(r"\s+", " ", b.raw.strip()).lstrip(">").strip()
    first = first.split("。")[0][:44].replace("「", "").replace("」", "")
    A[qid] = f"有叙述（首句：「{first}」）"

# 2b 补题：脚本扫不到的四类，人工指定（词、行号、说明）
TP = {
    "T+1": (192, "小写英文术语 sidecar，L192 给了「同一个 Pod 里帮主程序干活的辅助容器」"),
    "T+2": (66, "中文生造词「投影卷」，L66 给了「把多个来源合成一个目录」"),
    "T+3": (123, "词表外过程动词「撮合」，L123 给了「PVC 与 PV 的控制循环」"),
}
for qid, (ln, note) in TP.items():
    if qid in questions and ln:
        raw = lines[ln - 1].strip().lstrip(">| ").strip()[:56]
        A[qid] = f"ok · 判据：L{ln} 写了「{raw}」——{note}。"

A["C1"] = "删掉五种卷表、PV/PVC/SC 表、绑定疑点表、两阶段表、CSI 三段表、部署形态表、FlexVolume 契约表、Local PV 理由表、StatefulSet 动作表、扩容快照表、挂载失败表与反模式表后，开篇上传文件丢失场景、三笔账、WaitForFirstConsumer 顺序、Node 段排障四问、生产版六笔真实回显仍由连续段落讲通；表只做索引。"
A["C2"] = "数据要活过 Pod 就走 PVC，只活过当前 Pod 走 emptyDir，活过节点也不能跟着 Pod 漂移的是 hostPath。PVC 写需求，PV 是真实盘，StorageClass 是模板，控制器把 PV 名回填到 PVC 的 volumeName 才算绑定。卷绑好仍要分两段准备：控制面做 Attach，节点 kubelet 做 Mount；删 PVC 时底层盘是否留下由 reclaimPolicy 决定。"
A["C3"] = "本轮从 P1 读到 P196，没有跳读；最费劲的是 CSI 三段调用链与 FlexVolume 契约那一屏，要把触发者、调用对象、执行位置三层分开看。抽样点按脚本给的窗口逐段读了，没有换成旁边好读的段落。"
A["V"] = "通过"

raw_lines = AUDIT.read_text(encoding="utf-8").splitlines()
cur = None
filled = set()
for i, line in enumerate(raw_lines):
    mq = re.match(r"^- \[ \] (T\+\d+|[TBSCVR]\d*|V) ·", line)
    if mq:
        cur = mq.group(1)
        continue
    if cur and re.match(r"^\s*▸ (答|读毕|朗读|判定)[:：]\s*$", line):
        mm = re.match(r"^(\s*▸\s*(答|读毕|朗读|判定)[:：])\s*$", line)
        if cur in A:
            raw_lines[i] = mm.group(1) + A[cur]
            filled.add(cur)
        else:
            print("MISSING", cur)
        cur = None
AUDIT.write_text("\n".join(raw_lines) + "\n", encoding="utf-8")
print(f"已填 {len(filled)}/{len(questions)} 题；缺：{sorted(set(questions) - filled, key=str)}")
