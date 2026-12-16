#!/usr/bin/env python3
"""3.3 独立回查：verify 只查行号存在，这里逐条查判据引文是否真在该行、S 首句是否在窗口。"""
import importlib.util, re, sys
from pathlib import Path
spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec); sys.modules['frg'] = frg; spec.loader.exec_module(frg)
root = Path('/Users/shgopher/Desktop/family/luban')
art = root / 'v2/需求/3-行业合规与外部约束/3.3-数据出境与数据主权.md'
aud = root / '.audit/3.3-数据出境与数据主权-首读-2026-12-16.md'
text = art.read_text(encoding='utf-8'); lines = text.splitlines()
src, qs, ans, _ = frg.parse_audit(aud)
assert src == frg.sha1_text(text), 'sha mismatch'
bad = []
for qid, a in ans.items():
    if not qid.startswith('T'):
        continue
    m = re.search(r'L(\d+)\s*写了「([^」]+)」', a)
    if not m:
        bad.append((qid, 'NO_CITE', a[:60])); continue
    n, cite = int(m.group(1)), m.group(2)
    if n > len(lines) or cite not in lines[n-1]:
        bad.append((qid, f'L{n}', cite[:50]))
blocks = {b.idx: b for b in frg.parse_blocks(text)}
sbad = []
for qid, a in ans.items():
    if not qid.startswith('S'):
        continue
    quote = frg.quoted_first_sentence(a)
    m = re.search(r'P(\d+)(?:-P(\d+))?', qs[qid])
    if not quote or not m:
        sbad.append((qid, 'NO_QUOTE')); continue
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    if not any(frg.prefix_match(quote, blocks[i].raw) for i in range(lo, hi+1) if i in blocks):
        sbad.append((qid, quote[:40]))
print(f'判据引文 {sum(1 for q in ans if q.startswith("T"))} 条，mismatch={len(bad)}')
for x in bad: print('  ', x)
print(f'S 首句 {sum(1 for q in ans if q.startswith("S"))} 条，mismatch={len(sbad)}')
for x in sbad: print('  ', x)
sys.exit(1 if bad or sbad else 0)
