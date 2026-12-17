#!/usr/bin/env python3
"""独立回查 53.2 答卷：verify 只查行号存在，这里逐条查引文片段与 S 首句是否真的落在所指行。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

ART = ROOT / ".audit/53.2-单元测试-首读-终稿-2026-12-16.md"
SRC = ROOT / "v2/L5-工程效能/53-测试与质量保障/53.2-单元测试.md"

src_lines = SRC.read_text(encoding="utf-8").splitlines()
src, questions, answers, fields = frg.parse_audit(ART)
blocks = frg.parse_blocks(SRC.read_text(encoding="utf-8"))
by_idx = {b.idx: b for b in blocks}

bad = []
# 1) 指纹一致
sha = frg.sha1_text(SRC.read_text(encoding="utf-8"))
if src != sha:
    bad.append(f"指纹不一致：工件 {src} vs 正文 {sha}")

# 2) 每条 ok 的判据行 Lxx 附近 +-1 行，是否含有答案里「Lxx」后面给出的关键引文片段（取「」内或前 12 字）
def norm(s):
    return re.sub(r"[\s`*#>|_—–\-·、，。：；！？「」“”（）()\[\]…]", "", s)

for qid, a in answers.items():
    if not qid.startswith("T") or "ok" not in a:
        continue
    m = re.search(r"L(\d{1,5})", a)
    if not m:
        continue
    ln = int(m.group(1))
    if ln < 1 or ln > len(src_lines):
        bad.append(f"{qid} 行号越界 L{ln}")
        continue
    # 取判据行及后一行拼成窗口
    window = norm(" ".join(src_lines[ln - 1: min(ln + 1, len(src_lines))]))
    # 答案里「」内的引文片段，或「给/说/定义」后的短语；只取长度 >=4 的中文片段做包含检查
    quoted = re.findall(r"「([^」]{4,40})」", a)
    probes = [q for q in quoted if re.search(r"[\u4e00-\u9fff]", q)]
    # 去掉明显的通用词
    probes = [p for p in probes if p not in ("没有错误", "测试挂了", "科学计数法")]
    if not probes:
        continue
    hit = any(norm(p) in window for p in probes)
    if not hit:
        bad.append(f"{qid} L{ln} 引文不匹配：答案引 {probes[:2]} / 正文窗口 {window[:60]}")

# 3) S 首句确实落在指定窗口
for qid, a in answers.items():
    if not qid.startswith("S"):
        continue
    q = questions.get(qid, "")
    mq = re.search(r"P(\d+)(?:-P(\d+))?", q)
    if not mq:
        continue
    lo, hi = int(mq.group(1)), int(mq.group(2) or mq.group(1))
    quote = frg.quoted_first_sentence(a)
    if not quote:
        bad.append(f"{qid} 无引文")
        continue
    win_blocks = [by_idx[i] for i in range(lo, hi + 1) if i in by_idx]
    if not any(frg.prefix_match(quote, b.raw) for b in win_blocks):
        bad.append(f"{qid} 首句不在 P{lo}-P{hi}：{quote}")

# 4) 0 空答
for qid, a in answers.items():
    if qid != "V" and frg.is_empty_answer(a):
        bad.append(f"{qid} 空答")

print(f"稿件指纹 {sha[:12]} / {len(src_lines)} 行；答卷 {len(answers)} 题")
if bad:
    print(f"✗ 独立回查发现 {len(bad)} 处不一致：")
    for b in bad:
        print("  -", b)
    sys.exit(1)
print("✓ 独立回查通过：指纹一致，判据引文与 S 首句全部对得上正文，无空答")
