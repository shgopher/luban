# -*- coding: utf-8 -*-
"""独立回查：T 题判据里的引文是否真在所指行附近；S 题首句 verify 已查，这里只补 T。"""
import re
from pathlib import Path

ART = Path('/Users/shgopher/Desktop/family/luban/v2/L5-工程效能/55-发布与回滚/55.1-发布策略.md')
AUD = Path('/Users/shgopher/Desktop/family/luban/.audit/55.1-发布策略-首读-2026-12-17.md')

lines = ART.read_text(encoding='utf-8').splitlines()

def norm(s):
    return re.sub(r'[\s`*#>|_—–\-·、，。：；！？「」“”（）()\[\]…]', '', s)

bad = []
for raw in AUD.read_text(encoding='utf-8').splitlines():
    m = re.match(r'\s+▸\s*(?:答|朗读)：(.*)$', raw)
    if not m:
        continue
    ans = m.group(1)
    lm = re.search(r'L(\d+)', ans)
    qm = re.search(r'「([^」]{4,80})」', ans)
    if not lm or not qm:
        continue
    refs = [int(x) for x in re.findall(r'L(\d+)', ans)]
    window = ''
    for ln in refs:
        window += norm('\n'.join(lines[max(0, ln - 2):min(len(lines), ln + 2)]))
    parts = [norm(p) for p in qm.group(1).split('…') if len(norm(p)) >= 4]
    if parts and not all(p in window for p in parts):
        bad.append((refs[0], qm.group(1), ans[:80]))

print('checked quote-bearing T answers; mismatches:', len(bad))
for ln, q, a in bad:
    print(f'L{ln} quote={q!r} answer={a}')
