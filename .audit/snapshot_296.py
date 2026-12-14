import json, re
from pathlib import Path
AUDIT = Path('/Users/shgopher/Desktop/family/luban/.audit/29.6-事件风暴工作坊-首读-2026-12-13.md')
lines = AUDIT.read_text(encoding='utf-8').splitlines()
data = {'terms': {}, 'fixed': {}}
for i, line in enumerate(lines):
    m = re.match(r'- \[[ x]\] (T\d+) · P\d+ L\d+ · [^「]*「([^」]+)」', line)
    qid = None
    if m:
        qid = m.group(1)
    else:
        m2 = re.match(r'- \[[ x]\] (R0|T\+\d+|C\d+|V) · ', line)
        if m2:
            qid = m2.group(1)
    if not qid:
        continue
    for j in range(i + 1, min(i + 4, len(lines))):
        am = re.match(r'\s*▸ (?:答|判定)：(.*)', lines[j])
        if am:
            if qid.startswith('T') and not qid.startswith('T+'):
                data['terms'][m.group(2)] = am.group(1)
            else:
                data['fixed'][qid] = am.group(1)
            break
Path('/Users/shgopher/Desktop/family/luban/.audit/answers_296.json').write_text(
    json.dumps(data, ensure_ascii=False, indent=2), encoding='utf-8')
print(f"snapshotted {len(data['terms'])} terms + {len(data['fixed'])} fixed answers")
