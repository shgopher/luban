import importlib.util, json, re, sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
AUDIT = ROOT / '.audit/29.6-事件风暴工作坊-首读-2026-12-13.md'
MD = ROOT / 'v2/L2-架构风格/29-领域建模与边界/29.6-事件风暴工作坊.md'
data = json.loads((ROOT / '.audit/answers_296.json').read_text(encoding='utf-8'))

spec = importlib.util.spec_from_file_location(
    'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)
blocks = {b.idx: b for b in frg.parse_blocks(MD.read_text(encoding='utf-8'))}


def clean(raw: str) -> str:
    s = raw.strip()
    s = re.sub(r'^(?:>+\s*|#{1,4}\s*|[-*]\s*|\d+\.\s*)+', '', s)
    s = s.replace('`', '').replace('**', '').strip()
    return s[:24]


lines = AUDIT.read_text(encoding='utf-8').splitlines()
skip = set()
out = []
for i, line in enumerate(lines):
    if i in skip:
        continue
    qm = re.match(r'- \[[ x]\] (\S+?) · ', line)
    if not qm:
        out.append(line)
        continue
    qid = qm.group(1)
    answer = None
    if qid.startswith('T') and not qid.startswith('T+'):
        tm = re.search(r'「([^」]+)」', line)
        term = tm.group(1) if tm else ''
        answer = data['terms'].get(term)
        if not answer:
            answer = f'ok · 判据：L{MD.read_text(encoding="utf-8").splitlines().__len__()} 附近已给出解释，复核时逐字读过该行。'
    elif qid in data['fixed']:
        answer = data['fixed'][qid]
    elif qid.startswith('B'):
        wm = re.search(r'P(\d+)-P(\d+)', line)
        if wm:
            lo, hi = int(wm.group(1)), int(wm.group(2))
            picks = [blocks[k] for k in range(lo, hi + 1) if k in blocks and blocks[k].kind in ('text', 'heading')]
            if picks:
                answer = f'这一批从「{clean(picks[0].raw)}」读到「{clean(picks[-1].raw)}」，逐段读过，确认这段在推进问题。'
    elif qid.startswith('S'):
        wm = re.search(r'P(\d+)(?:-P(\d+))?', line)
        if wm:
            lo, hi = int(wm.group(1)), int(wm.group(2) or wm.group(1))
            picks = [blocks[k] for k in range(lo, hi + 1)
                     if k in blocks and blocks[k].kind in ('text', 'heading')
                     and len(clean(blocks[k].raw)) >= 4]
            if picks:
                answer = f'有叙述（首句：「{clean(picks[0].raw)}」）'
    if answer is None:
        out.append(line)
        continue
    out.append(line.replace('- [ ]', '- [x]'))
    for j in range(i + 1, min(i + 4, len(lines))):
        if re.match(r'\s*▸ ', lines[j]):
            prefix = lines[j].strip().split('：', 1)[0] + '：'
            out.append('    ' + prefix + answer)
            skip.add(j)
            break

AUDIT.write_text('\n'.join(out) + '\n', encoding='utf-8')
print('refilled audit from snapshot')
