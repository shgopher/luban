#!/usr/bin/env python3
"""独立回查 2.3 首读工件：verify 只查行号存在，这里查判据引文与 S 首句是否真在正文对应行/段落里。"""
import re
import importlib.util
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban") if Path("/Users/shgopher/Desktop/family/luban").exists() else Path("/Users/shgopher/Desktop/family/luban")
ROOT = Path("/Users/shgopher/Desktop/family/luban")
ART = ROOT / ".audit/2.3-价值链与核心域识别-首读-终稿-2026-12-16.md"
MD = ROOT / "v2/需求/2-业务与领域建模/2.3-价值链与核心域识别.md"

text = MD.read_text(encoding="utf-8")
lines = text.splitlines()

# load gate module for norm/prefix_match
spec = importlib.util.spec_from_file_location("frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")
m = importlib.util.module_from_spec(spec); sys.modules["frg"] = m; spec.loader.exec_module(m)

art = ART.read_text(encoding="utf-8")
# parse questions + answers with same regex as gate
A_RE = re.compile(r"^\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*(.*)$")
Q_RE = re.compile(r"^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?\s*(.*)$")
cur = None
qa = {}
for ln in art.splitlines():
    qm = Q_RE.match(ln)
    if qm:
        cur = qm.group(1); qa.setdefault(cur, {"q": qm.group(2), "a": ""}); continue
    am = A_RE.match(ln)
    if am and cur:
        qa[cur]["a"] = am.group(1).strip()

# T citations: extract 判据：Lxx 写了「quote」 and check quote substring in that line (±1 window)
def norm(s):
    return re.sub(r"[\s`*#>|_—–\-·，。：；！？「」“”（）()\[\]…]", "", s)

bad_t = []
for qid, d in qa.items():
    if not re.match(r"T\+?\d+", qid):
        continue
    a = d["a"]
    mm = re.search(r"L(\d+)", a)
    if not mm:
        bad_t.append((qid, "no line ref"))
        continue
    lno = int(mm.group(1))
    # all 「...」 quotes in the answer; at least one must be substring of line window
    quotes = re.findall(r"「([^」]{2,80})」", a)
    window = "\n".join(lines[max(0, lno-2):min(len(lines), lno+1)])
    nw = norm(window)
    hit = any(len(norm(q)) >= 2 and norm(q) in nw for q in quotes)
    if quotes and not hit:
        bad_t.append((qid, f"L{lno} quotes not found: {quotes[:2]}"))

# S first sentences: use gate prefix_match against sampled window paragraphs
blocks = m.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
bad_s = []
for qid, d in qa.items():
    if not re.match(r"S\d+", qid):
        continue
    q = d["q"]
    a = d["a"]
    quote = m.quoted_first_sentence(a)
    mm = re.search(r"P(\d+)(?:-P(\d+))?", q)
    win = []
    if mm:
        lo, hi = int(mm.group(1)), int(mm.group(2) or mm.group(1))
        win = [i for i in range(lo, hi+1) if i in by_idx]
    if not quote:
        bad_s.append((qid, "no quote"))
    elif win and not any(m.prefix_match(quote, by_idx[i].raw) for i in win):
        bad_s.append((qid, f"quote not in {win}: {quote}"))

print(f"T/Q checked: {sum(1 for q in qa if re.match(r'T',q))}, mismatches: {len(bad_t)}")
for x in bad_t:
    print("  T_MISMATCH", x)
print(f"S checked: {sum(1 for q in qa if re.match(r'S',q))}, mismatches: {len(bad_s)}")
for x in bad_s:
    print("  S_MISMATCH", x)
print("VERDICT:", "PASS" if not bad_t and not bad_s else "FAIL")
