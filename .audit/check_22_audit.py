#!/usr/bin/env python3
"""Independent回查：verify 只查行号存在，这里逐字核对判据引文与 S 首句。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
SRC = ROOT / 'v2/需求/2-业务与领域建模/2.2-业务流程建模.md'
AUD = ROOT / '.audit/2.2-业务流程建模-首读-终稿-2026-12-16.md'

spec = importlib.util.spec_from_file_location(
    'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = SRC.read_text(encoding='utf-8')
lines = text.splitlines()
blocks = {b.idx: b for b in frg.parse_blocks(text)}
src_sha, questions, answers, fields = frg.parse_audit(AUD)

bad = []
if src_sha != frg.sha1_text(text):
    bad.append(f'source-sha1 mismatch: audit={src_sha} src={frg.sha1_text(text)}')

n_t = n_s = 0
for qid, a in answers.items():
    if qid.startswith('T'):
        n_t += 1
        m = re.search(r'判据：L(\d+) 写了「([^」]+)」', a)
        if not m:
            bad.append(f'{qid}: 没有可解析的判据引文: {a[:70]}')
            continue
        ln, snippet = int(m.group(1)), m.group(2)
        if ln > len(lines) or snippet not in lines[ln - 1]:
            bad.append(f'{qid}: L{ln} 引文不匹配: {snippet!r} | {lines[ln-1][:110] if ln <= len(lines) else "OUT"}')
    elif qid.startswith('S'):
        n_s += 1
        if not a.startswith('有叙述'):
            bad.append(f'{qid}: 不是有叙述答案: {a[:60]}')
            continue
        m = re.search(r'首句：「([^」]+)」', a)
        q = questions.get(qid, '')
        pm = re.search(r'P(\d+)(?:-P(\d+))?', q)
        if not m or not pm:
            bad.append(f'{qid}: 缺首句或抽样窗口: {a[:60]}')
            continue
        lo, hi = int(pm.group(1)), int(pm.group(2) or pm.group(1))
        quote = m.group(1)
        if not any(frg.prefix_match(quote, blocks[i].raw) for i in range(lo, hi + 1) if i in blocks):
            bad.append(f'{qid}: 首句不在 P{lo}-P{hi}: {quote!r}')

print(f'checked T={n_t} S={n_s} sha1={src_sha[:8]}')
if bad:
    for x in bad:
        print('MISMATCH', x)
    sys.exit(1)
print('all citations and first sentences match the current manuscript')
