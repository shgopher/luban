#!/usr/bin/env python3
"""51.3 首读答卷独立回查：verify 只查行号存在，这里逐字核对引文与指纹。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
ART = ROOT / 'v2/L5-工程效能/51-版本与协作/51.3-语义化版本与变更日志.md'
AUDIT = ROOT / '.audit/51.3-语义化版本与变更日志-首读-终稿-2026-12-16.md'

spec = importlib.util.spec_from_file_location(
    'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = ART.read_text()
lines = text.splitlines()
src, q, answers, fields = frg.parse_audit(AUDIT)
errs = []

if src != frg.sha1_text(text):
    errs.append(f'指纹不一致：工件 {src}，正文 {frg.sha1_text(text)}')
if len(answers) != 101:
    errs.append(f'答卷数 {len(answers)}，应为 101')
empty = [k for k, v in answers.items() if k != 'V' and frg.is_empty_answer(v)]
if empty:
    errs.append(f'空答：{empty}')

for qid, ans in answers.items():
    if not qid.startswith('T'):
        continue
    m = re.search(r'L(\d+) 写了「([^」]+)」', ans)
    if not m:
        errs.append(f'{qid} 判据格式不符：{ans[:60]}')
        continue
    n, quote = int(m.group(1)), m.group(2)
    if n > len(lines) or quote not in lines[n - 1]:
        errs.append(f'{qid} 引文未命中 L{n}：{quote}')

blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
for qid, ans in answers.items():
    if not qid.startswith('S'):
        continue
    quote = frg.quoted_first_sentence(ans)
    m = re.search(r'P(\d+)(?:-P(\d+))?', q[qid])
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    if not quote or not any(frg.prefix_match(quote, by_idx[i].raw)
                            for i in range(lo, hi + 1) if i in by_idx):
        errs.append(f'{qid} 首句在窗口内找不到：{quote}')

production = [l for l in lines if l.strip()]
start = next(i for i, l in enumerate(lines) if l.startswith('## 生产版'))
end = next(i for i, l in enumerate(lines) if l.startswith('## 反模式'))
seg = lines[start:end]
seg_nb = ''.join(l for l in seg if l.strip())
all_nb = ''.join(production)
line_ratio = len(seg) / len(lines)
char_ratio = len(seg_nb) / len(all_nb)
if min(line_ratio, char_ratio) < 0.25:
    errs.append(f'生产版占比不足：行 {line_ratio:.2%}，非空白字符 {char_ratio:.2%}')

print(f'稿件 sha1: {src}')
print(f'答卷 {len(answers)} 条；T/T+ 判据与 S 首句逐字回查：{len(errs)} 处不一致')
print(f'生产版：{len(seg)}/{len(lines)} 行 = {line_ratio:.2%}；'
      f'{len(seg_nb)}/{len(all_nb)} 非空白字符 = {char_ratio:.2%}')
if errs:
    print('\n'.join(errs))
    sys.exit(1)
print('INDEPENDENT_CHECK_PASS')
