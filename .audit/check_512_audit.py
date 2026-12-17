import sys, importlib.util, re
from pathlib import Path

sp = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
m = importlib.util.module_from_spec(sp); sys.modules['frg'] = m; sp.loader.exec_module(m)

src = Path('/Users/shgopher/Desktop/family/luban/v2/L5-工程效能/51-版本与协作/51.2-代码评审.md')
audit = Path('/Users/shgopher/Desktop/family/luban/.audit/51.2-代码评审-首读-终稿-2026-12-16.md')
text = src.read_text()
srcsha, questions, answers, fields = m.parse_audit(audit)
lines = text.splitlines()

errs = []
# 1. 指纹一致
if srcsha != m.sha1_text(text):
    errs.append('source-sha1 mismatch')

# 2. 所有 L 引用不越界
for q, a in answers.items():
    for n in re.findall(r'L(\d{1,5})', a):
        if int(n) > len(lines):
            errs.append(f'{q} L{n} out of range')

# 3. T 题判据里的「」引文必须逐字出现在所指行（归一化后）
norm = lambda s: re.sub(r'[\s`*#>|_—–\-·、，。：；！？「」“”（）()\[\]…]', '', s)
def line_norm(n):
    return norm(lines[n-1]) if 1 <= n <= len(lines) else ''
n_quote = 0
for q, a in answers.items():
    if not q.startswith('T'):
        continue
    lnums = [int(x) for x in re.findall(r'L(\d{1,5})', a)]
    quotes = re.findall(r'「([^」]{4,80})」', a)
    for qu in quotes:
        qn = norm(qu)
        if not qn:
            continue
        n_quote += 1
        if not any(qn in line_norm(n) for n in lnums):
            errs.append(f'{q} quote mismatch: {qu[:40]}')

# 4. S 题首句必须在窗口某段开头
blocks = m.parse_blocks(text)
by = {b.idx: b for b in blocks}
for q, a in answers.items():
    if not q.startswith('S'):
        continue
    qq = m.quoted_first_sentence(a)
    qs = questions.get(q, '')
    mm = re.search(r'P(\d+)(?:-P(\d+))?', qs)
    if not qq or not mm:
        continue
    lo, hi = int(mm.group(1)), int(mm.group(2) or mm.group(1))
    if not any(m.prefix_match(qq, by[i].raw) for i in range(lo, hi+1) if i in by):
        errs.append(f'{q} S first sentence mismatch: {qq}')

print('answers', len(answers), 'quotes checked', n_quote, 'errors', len(errs))
for e in errs[:40]:
    print(' -', e)
sys.exit(1 if errs else 0)
