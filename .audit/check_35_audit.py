#!/usr/bin/env python3
# 独立回查：verify 只查行号存在，这里逐条查引文是否在指定行逐字出现、S 首句是否匹配窗口。
import importlib.util, re, sys
from pathlib import Path
spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec); sys.modules['frg'] = frg; spec.loader.exec_module(frg)
root = Path('/Users/shgopher/Desktop/family/luban')
article = root / 'v2/需求/3-行业合规与外部约束/3.5-审计与取证.md'
audit = root / '.audit/3.5-审计与取证-首读-终稿-2026-12-16.md'
text = article.read_text(encoding='utf-8'); lines = text.splitlines()
blocks = {b.idx: b for b in frg.parse_blocks(text)}
_, questions, answers, _ = frg.parse_audit(audit)
src = re.search(r'source-sha1：([0-9a-f]{40})', audit.read_text(encoding='utf-8')).group(1)
print('sha1 match:', src == frg.sha1_text(text), src)
bad = []
for qid, a in answers.items():
    if qid.startswith('T') and '判据' in a:
        m = re.search(r'L(\d+) 写了「([^」]+)」', a)
        if not m:
            bad.append((qid, 'no citation parse', a[:60])); continue
        ln, sub = int(m.group(1)), m.group(2)
        if ln > len(lines) or sub not in lines[ln-1]:
            bad.append((qid, f'L{ln} mismatch', sub[:60]))
    if qid.startswith('S'):
        q = questions.get(qid, '')
        wm = re.search(r'P(\d+)(?:-P(\d+))?', q)
        quote = frg.quoted_first_sentence(a)
        if not wm or not quote:
            bad.append((qid, 'no quote/window', a[:60])); continue
        lo, hi = int(wm.group(1)), int(wm.group(2) or wm.group(1))
        win = [i for i in range(lo, hi+1) if i in blocks]
        if not any(frg.prefix_match(quote, blocks[i].raw) for i in win):
            bad.append((qid, f'prefix not in P{lo}-P{hi}', quote))
print('T citations:', sum(1 for q,a in answers.items() if q.startswith('T') and '判据' in a))
print('S samples:', sum(1 for q in answers if q.startswith('S')))
print('total mismatches:', len(bad))
for b in bad: print('  ', b)
