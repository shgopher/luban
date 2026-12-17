#!/usr/bin/env python3
"""独立回查：T 题判据引文、S 题首句是否真的能在正文对应行/窗口找到。
first-read-gate.py verify 只查行号存在，不查引文内容；这里补这一刀。
"""
import re, sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
DOC = ROOT / 'v2/L5-工程效能/51-版本与协作/0-概论.md'
AUDIT = ROOT / '.audit/51-概论-首读-终稿-2026-12-16.md'

import importlib.util
spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec); sys.modules['frg'] = frg; spec.loader.exec_module(frg)

doc = DOC.read_text(encoding='utf-8')
lines = doc.splitlines()
blocks = frg.parse_blocks(doc)
by_idx = {b.idx: b for b in blocks}

audit = AUDIT.read_text(encoding='utf-8').splitlines()

def norm(s):
    return re.sub(r'[\s`*#>|_—–\-·、，。：；！？「」“”（）()\[\]…]', '', s)

# 收集每道题的 questions 与 answers：题目行带 Pxx Lxx，答案带引文
qid = None
qline = {}
ans = {}
for line in audit:
    m = re.match(r'^- \[ \] (T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\b(.*)$', line)
    if m:
        qid = m.group(1); qline[qid] = m.group(2); continue
    a = re.match(r'^\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*(.*)$', line)
    if a and qid:
        ans[qid] = a.group(1).strip()

errs = []
tc = sc = 0
for qid, a in ans.items():
    if qid.startswith('T'):
        m = re.search(r'判据：L(\d+)\s*写了「([^」]{4,90})」', a)
        if not m:
            if '判据' not in a:
                errs.append(f'{qid} 缺判据引文：{a[:40]}')
            continue
        lno, quote = int(m.group(1)), m.group(2)
        if lno > len(lines):
            errs.append(f'{qid} 行号 {lno} 超出正文'); continue
        if norm(quote) not in norm(lines[lno-1]):
            errs.append(f'{qid} 判据引文与 L{lno} 不符：引「{quote}」 行「{lines[lno-1][:70]}」')
        tc += 1
    elif qid.startswith('S'):
        m = re.search(r'首句：「([^」]{4,80})」', a)
        if not m:
            errs.append(f'{qid} 缺首句引文：{a[:40]}'); continue
        quote = m.group(1)
        q = qline.get(qid, '')
        wm = re.search(r'P(\d+)(?:-P(\d+))?', q)
        if not wm:
            errs.append(f'{qid} 找不到窗口'); continue
        lo, hi = int(wm.group(1)), int(wm.group(2) or wm.group(1))
        win = [by_idx[i].raw for i in range(lo, hi+1) if i in by_idx]
        if not any(norm(quote) in norm(raw[:120]) for raw in win):
            errs.append(f'{qid} 首句在 P{lo}-P{hi} 找不到：引「{quote}」')
        sc += 1

print(f'回查 {tc} 条 T 判据引文、{sc} 条 S 首句')
if errs:
    print(f'✗ mismatch {len(errs)} 条：')
    for e in errs[:20]: print('  -', e)
    sys.exit(1)
print('✓ 全部判据引文与 S 首句均与正文一致，mismatch 0')
