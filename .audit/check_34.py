#!/usr/bin/env python3
# 独立回查：verify 只查行号存在，这里逐题查引文是否真在该行、S 首句是否真在该窗口。
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
ARTICLE = ROOT / "v2/需求/3-行业合规与外部约束/3.4-行业规范.md"
AUDIT = ROOT / ".audit/3.4-行业规范-首读-2026-12-16.md" if False else ROOT / ".audit/3.4-行业规范-首读-2026-12-16.md"

spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

text = ARTICLE.read_text(encoding="utf-8")
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

src, questions, answers, fields = frg.parse_audit(AUDIT)
print("工件 sha1:", src)
print("实际稿 sha1:", frg.sha1_text(text))

bad = []
for qid, a in answers.items():
    if not qid.startswith("T"):
        continue
    m = re.search(r"L(\d+)[^「]*「([^」]+)」", a)
    if not m:
        bad.append(f"{qid} 没有可回查的引文")
        continue
    lno, quote = int(m.group(1)), m.group(2)
    if lno > len(lines):
        bad.append(f"{qid} 行号越界 L{lno}")
        continue
    # 允许「……」截断与空白差异，按归一化子串查
    q = frg._norm(quote)
    l = frg._norm(lines[lno - 1])
    if q and q not in l:
        bad.append(f"{qid} L{lno} 引文不匹配: {quote[:40]}")

smiss = []
for qid, a in answers.items():
    if not qid.startswith("S"):
        continue
    quote = frg.quoted_first_sentence(a)
    q = questions.get(qid, "")
    m = re.search(r"P(\d+)(?:-P(\d+))?", q)
    if not quote or not m:
        smiss.append(f"{qid} 缺首句或窗口")
        continue
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    win = [by_idx[i].raw for i in range(lo, hi + 1) if i in by_idx]
    if not any(frg.prefix_match(quote, w) for w in win):
        smiss.append(f"{qid} 首句不在窗口: {quote[:30]}")

print(f"T 引文 {sum(1 for q in answers if q.startswith('T'))} 条，mismatch {len(bad)}")
for x in bad:
    print("  MISMATCH", x)
print(f"S 首句 {sum(1 for q in answers if q.startswith('S'))} 条，mismatch {len(smiss)}")
for x in smiss:
    print("  MISMATCH", x)
print("RESULT", "OK" if not bad and not smiss else "FAIL")
