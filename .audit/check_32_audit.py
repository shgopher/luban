#!/usr/bin/env python3
"""独立回查 3.2 审计工件：T 题判据引文是否在所引行真实出现；S 题首句是否在窗口段首匹配。"""
import re, sys, importlib.util
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
ART = ROOT / ".audit/3.2-个人信息保护与GDPR-首读-终稿-2026-12-16.md"
SRC = ROOT / "v2/需求/3-行业合规与外部约束/3.2-个人信息保护与GDPR.md"

spec = importlib.util.spec_from_file_location("frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")
frg = importlib.util.module_from_spec(spec); sys.modules["frg"] = frg; spec.loader.exec_module(frg)

text = SRC.read_text(encoding="utf-8")
lines = text.splitlines()
_, questions, answers, _ = frg.parse_audit(ART)

# 1) T 题：抽取「判据：Lxx 写了「...」」中的引文，检查该引文的核心串是否在 Lxx 出现。
bad = []
count = 0
for qid, a in answers.items():
    if not qid.startswith("T"):
        continue
    m = re.search(r"L(\d{1,5})", a)
    if not m:
        continue
    lno = int(m.group(1))
    target = lines[lno - 1] if lno <= len(lines) else ""
    target_norm = frg._norm(target)
    # 取「写了」后引号内容，或整句取若干关键词核验
    qm = re.search(r"写了「([^」]{4,50})", a)
    if qm:
        quote = frg._norm(qm.group(1))
        # 允许引文是转述：只要引文里有连续 6 字出现在该行即算命中
        hit = any(quote[i:i+6] in target_norm for i in range(max(1, len(quote) - 5)))
        if not hit:
            bad.append(f"{qid} L{lno} 引文「{qm.group(1)[:24]}」在该行未逐字命中")
        count += 1

# 2) S 题：首句是否在指定窗口段的开头匹配
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
for qid, a in answers.items():
    if not qid.startswith("S"):
        continue
    q = questions.get(qid, "")
    pm = re.search(r"P(\d+)(?:-P(\d+))?", q)
    if not pm:
        continue
    lo, hi = int(pm.group(1)), int(pm.group(2) or pm.group(1))
    win = [by_idx[i] for i in range(lo, hi + 1) if i in by_idx]
    quote = frg.quoted_first_sentence(a)
    if quote and win and not any(frg.prefix_match(quote, b.raw) for b in win):
        bad.append(f"{qid} 首句「{quote[:20]}」在窗口 P{lo}-P{hi} 未命中")

print(f"独立回查：{count} 条 T 判据引文 + {sum(1 for q in answers if q.startswith('S'))} 条 S 首句")
if bad:
    print(f"不自洽 {len(bad)} 条：")
    for b in bad:
        print("  -", b)
    sys.exit(1)
print("全部命中，0 不自洽")
