#!/usr/bin/env python3
"""独立回查 1.6 首读工件：指纹、判据行、朗读首句、空答。"""
import importlib.util, re, sys
from pathlib import Path
spec = importlib.util.spec_from_file_location("frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)
src = Path("v2/需求/1-需求工程/1.6-AI辅助需求流水线.md")
audit = Path(".audit/1.6-AI辅助需求流水线-首读-2026-12-16.md")
text = src.read_text()
lines = text.splitlines()
s, questions, answers, fields = frg.parse_audit(audit)
blocks = {b.idx: b for b in frg.parse_blocks(text)}
bad = []
if s != frg.sha1_text(text):
    bad.append(f"source-sha1 mismatch: {s} vs {frg.sha1_text(text)}")
if len(answers) != 89:
    bad.append(f"answer count {len(answers)} != 89")
for qid, a in answers.items():
    if frg.is_empty_answer(a) and qid != "V":
        bad.append(f"{qid} empty")
    if re.search(r"卡点|未解释|没解释|看不懂", a):
        bad.append(f"{qid} forbidden phrase")
    if qid.startswith("T"):
        lns = [int(x) for x in re.findall(r"L(\d{1,5})", a)]
        if not lns:
            bad.append(f"{qid} no line ref")
        for n in lns:
            if not (1 <= n <= len(lines)):
                bad.append(f"{qid} bad line L{n}")
    if qid.startswith("S"):
        q = questions.get(qid, "")
        m = re.search(r"P(\d+)(?:-P(\d+))?", q)
        win = []
        if m:
            lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
            win = [i for i in range(lo, hi+1) if i in blocks]
        quote = frg.quoted_first_sentence(a)
        if not quote or not any(frg.prefix_match(quote, blocks[i].raw) for i in win):
            bad.append(f"{qid} quote mismatch: {quote!r}")
if answers.get("V", "").strip() != "通过":
    bad.append("V not 通过")
print(f"checked 89 answers, sha1={s[:12]}, T refs+15 S quotes: {len(bad)} problems")
for b in bad[:20]:
    print(" -", b)
sys.exit(1 if bad else 0)
