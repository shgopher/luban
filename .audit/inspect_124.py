#!/usr/bin/env python3
"""辅助：列出 12.4 首读工件 T/S 题的候选词与正文首现行号。"""
import importlib.util
import re
import sys
from pathlib import Path

SK = Path("/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")
spec = importlib.util.spec_from_file_location("frg", SK)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

SRC = Path("/Users/shgopher/Desktop/family/luban/v2/L0-运行时底座/12-集群资源调度/12.4-共享状态调度.md")
AUD = Path("/Users/shgopher/Desktop/family/luban/.audit/12.4-共享状态调度-首读-2026-12-14.md")
text = SRC.read_text(encoding="utf-8")
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
audit = AUD.read_text(encoding="utf-8")
questions = {}
for m in re.finditer(r"^- \[ \] (T\+?\d+|S\d+|B\d+|C[123]|R0|V)\s*·\s*(.*)$", audit, re.M):
    questions[m.group(1)] = m.group(2).strip()

def first_line(term):
    t = term.strip().strip("「」")
    for i, line in enumerate(lines):
        if t and t in line:
            return i + 1
    return None

for qid, q in questions.items():
    if qid.startswith("T"):
        m = re.search(r"「([^」]+)」", q)
        term = m.group(1) if m else ""
        print(f"{qid}\t{term}\tL{first_line(term)}\t{q[:110]}")
    elif qid.startswith("S"):
        m = re.search(r"P(\d+)(?:-P(\d+))?", q)
        if not m:
            continue
        lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
        segs = []
        for i in range(lo, hi + 1):
            b = by_idx.get(i)
            if not b:
                continue
            raw = b.raw.strip()
            if not raw or raw.startswith(("#", "|", "```", "!", ">", "-", "▸", "**Q")):
                continue
            segs.append(raw.replace("\n", " ")[:45])
        print(f"{qid}\tP{lo}-P{hi}\t" + " || ".join(segs[:3]))
