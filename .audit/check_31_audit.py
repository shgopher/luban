#!/usr/bin/env python3
"""独立回查 3.1 T0 工件：判据引文逐字命中、S 首句落在脚本窗口、指纹一致、补题数。"""
import sys, importlib.util, re, hashlib
from pathlib import Path

SCR = Path("/Users/shgopher/.workbuddy/skills/luban-writing/scripts")
spec = importlib.util.spec_from_file_location("frg", SCR / "first-read-gate.py")
frg = importlib.util.module_from_spec(spec); sys.modules["frg"] = frg; spec.loader.exec_module(frg)

root = Path("/Users/shgopher/Desktop/family/luban")
art = root / "v2/需求/3-行业合规与外部约束/3.1-等级保护与网络安全法.md"
aud = root / ".audit/3.1-等级保护与网络安全法-首读-终稿-2026-12-16.md"
text = art.read_text(encoding="utf-8")
lines = text.splitlines()
src = aud.read_text(encoding="utf-8")
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

sha = hashlib.sha1(text.encode()).hexdigest()
m_src = re.search(r"source-sha1：([0-9a-f]+)", src)
print(f"source-sha1 in audit: {m_src.group(1) if m_src else 'MISSING'}")
print(f"article sha1        : {sha}")
assert m_src and m_src.group(1) == sha, "指纹不一致"

answers, questions = {}, {}
cur = None
for line in src.splitlines():
    q = re.match(r"-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?\s*(.*)$", line)
    if q:
        cur = q.group(1); questions[cur] = q.group(2); continue
    a = re.match(r"\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*(.*)$", line)
    if a and cur:
        answers[cur] = a.group(1)

bad = []
checked = 0
for qid, ans in answers.items():
    for lm in re.finditer(r"判据：L(\d+)\s*写了「([^」]+)」", ans):
        n, sub = int(lm.group(1)), lm.group(2)
        checked += 1
        if n < 1 or n > len(lines) or sub not in lines[n - 1]:
            bad.append(f"{qid} 判据 L{n} 不含「{sub[:30]}」")

for qid, ans in answers.items():
    if not qid.startswith("S"):
        continue
    quote = frg.quoted_first_sentence(ans)
    q = questions.get(qid, "")
    mm = re.search(r"P(\d+)(?:-P(\d+))?", q)
    if not mm or not quote:
        bad.append(f"{qid} 缺首句或窗口"); continue
    lo, hi = int(mm.group(1)), int(mm.group(2) or mm.group(1))
    hit = any(frg.prefix_match(quote, by_idx[i].raw) for i in range(lo, hi + 1) if i in by_idx)
    if not hit:
        bad.append(f"{qid} 首句「{quote[:24]}」不在 P{lo}-P{hi}")

tp = [q for q in questions if q.startswith("T+")]
print(f"判据引文核对 {checked} 条，S 首句 {sum(1 for q in answers if q.startswith('S'))} 条，补题 {len(tp)} 条")
print("mismatch:", len(bad))
for b in bad:
    print(" -", b)
sys.exit(1 if bad or len(tp) < 3 else 0)
