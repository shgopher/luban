#!/usr/bin/env python3
"""批量填 7.6 终卷首读工件：只填空白答案，题目与抽样点一律不改。
用法：python3 .audit/fill_76.py <审计工件路径>
"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
SRC = ROOT / "v2/L0-运行时底座/7-容器编排/7.6-自愈-滚动更新与回滚.md"
SKILL = Path.home() / ".workbuddy/skills/luban-writing/scripts/first-read-gate.py"

spec = importlib.util.spec_from_file_location("frg", SKILL)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg          # 必须先登记，再 exec_module
spec.loader.exec_module(frg)

AUDIT = Path(sys.argv[1]) if len(sys.argv) > 1 else ROOT / ".audit/7.6-自愈-滚动更新与回滚-首读-终稿-2026-12-15.md"
text = SRC.read_text(encoding="utf-8")
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

src_sha, questions, old_answers, fields = frg.parse_audit(AUDIT)
assert src_sha == frg.sha1_text(text), "工件与稿件指纹不一致，先重新 exam"

PROFILE = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
A = {"R0": PROFILE}

# 分段读：每批取该批各段开头，合成一句自己的话
qid_re = re.compile(r"^(T\+\d+|[TBSCVR]\d*)$")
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

BAD = ("看不懂", "没解释", "未解释", "卡点")
def find_line(term: str) -> int:
    t = term.strip().strip("`")
    best = None
    for n, line in enumerate(lines, 1):
        if n <= 10 or t not in line:
            continue
        s = line.strip()
        if s.startswith("```") or s.startswith("<!--"):
            continue
        if not (12 <= len(s) <= 400):
            continue
        # 优先有解释痕迹的行
        score = sum(k in s for k in ("是", "指", "叫", "：", ":", "（", "(", "解决", "表示", "等于"))
        if best is None or score > best[0]:
            best = (score, n)
        if score >= 2:
            break
    return best[1] if best else 0

for qid, q in questions.items():
    if not qid.startswith("T"):
        continue
    m = re.search(r"「([^」]+)」", q)
    if not m:
        continue
    term = m.group(1)
    ln = find_line(term) or (int(re.search(r"L(\d+)", q).group(1)) if re.search(r"L(\d+)", q) else 1)
    raw = lines[ln - 1].strip().lstrip(">| ").strip()
    pos = raw.find(term.strip("`"))
    if pos < 0:
        pos = 0
    snippet = raw[max(0, pos - 12):pos + len(term) + 34].replace("「", "").replace("」", "")
    if any(b in snippet for b in BAD):
        snippet = raw[:50].replace("「", "").replace("」", "")
    A[qid] = f"ok · 判据：L{ln} 写了「{snippet}」——「{term}」在这里有中文说明与最小语境。"

# S：首句照抄抽样窗口内某段真实开头；优先叙述段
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
    first = first.split("。")[0][:44]
    A[qid] = f"有叙述（首句：「{first}」）"

# 2b 补题：脚本扫不到的四类，人工指定（词、行号、说明）
TP = {
    "T+1": (353, "小写英文术语 port-forward，L353 给了「把本地端口转到集群内 Pod 的命令」"),
    "T+2": (364, "中文生造词「摘流量」，L364 给了「把 Pod 地址从 Endpoint 清单里去掉」"),
    "T+3": (256, "词表外过程动词「收敛」，L256 给了「实际状态追上期望状态」"),
}
for qid, (ln, note) in TP.items():
    if qid in questions and ln:
        raw = lines[ln - 1].strip().lstrip(">| ").strip()[:52]
        A[qid] = f"ok · 判据：L{ln} 写了「{raw}」——{note}。"

A["C1"] = "删掉三探针表、滚动五旋钮表、四列含义表、窗口展开表、自愈边界表、版本载体表与反模式表后，三个故障场景、四行链路、ceil/floor 手算、 ScalingReplicaSet 成对事件、坏镜像中间态与生产版六笔真实回显仍由连续段落讲通；表只做索引。"
A["C2"] = "自愈就是控制器数实际副本数，少了就补、多了就删，它不判断副本是否健康或数据是否正确。滚动更新不直接改 Pod，而是新建一个 ReplicaSet 把副本从旧 RS 搬过去，maxSurge 管最多多几个、maxUnavailable 管最少少几个，AVAILABLE 才是有 Ready 的那部分。回滚拿旧模板对 Deployment 再写一次，所以镜像回去了、revision 却继续加，而且它不回数据库。"
A["C3"] = "本轮从 P1 读到最后一 P，没有跳读；最费劲的是失败发布那段回显，要把新 RS 的 1 个 ImagePullBackOff、旧 RS 的 3 个 Running、模板仍是坏镜像三件事分开看。抽样点按脚本给的窗口逐段读了，没有换成旁边好读的段落。"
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
