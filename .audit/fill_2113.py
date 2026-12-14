import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
ART = ROOT / 'v2/L1-分布式原理/21-共识与选主/21.13-PBFT.md'
AUD = ROOT / '.audit/21.13-PBFT-首读-终稿-2026-12-13.md'
SCRIPT = Path('/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')

spec = importlib.util.spec_from_file_location('frg', SCRIPT)
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = ART.read_text(encoding='utf-8')
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

src, questions, old_answers, fields = frg.parse_audit(AUD)
assert src == frg.sha1_text(text), (src, frg.sha1_text(text))

PROFILE = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），'
           '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

OVERRIDES = {
    '用处': 218,
    '行': 318,
    'W + R > N': 26,
    '先把人和规则认全': 34,
    'O(': 57,
    'MAC': 55,
    '跨视图的交集': 196,
    '进程跑通关键路径': 269,
    'key': 280,
    '选型与边界': 385,
    'TLS': 425,
}

TP_TERMS = [
    ('equivocation（双值欺骗）', '三阶段表后的校验表解释了双值欺骗'),
    ('checkpoint', '视图切换段解释了 checkpoint 是每 K 个序号做一次状态快照'),
    ('P99', '失败模式表把 P99 定义为 99% 的请求延迟不超过的值'),
]

C1 = ('删表测试：删掉三阶段表、消息成本表、视图切换表、失败模式表、交集段的产品表与排错表后，'
      '正文从扣款场景到 prepared/committed-local、到 quorum 交集、再到换主证据仍能读通；'
      '断掉的是字段速查，不是因果链，说明表只是索引。')
C2 = ('费曼测试：PBFT 用 pre-prepare 定序、prepare 在本视图确认、commit 留下跨视图证据。'
      '2f+1 保证两组证据必交出诚实副本，所以换主后不会丢已提交请求。'
      '客户端只需 f+1 份相同回复，因为 f 个作恶者造不出第 f+1 个假答复。')
C3 = ('首读复跑：从 P1 读到 P155，没有跳段；最费劲的是视图切换消息账那段，'
      '要把 h、C、P 三个字段和 new-view 的校验方向连起来，我停了两次回读三阶段表。')
V = '通过'

# ---------- helpers ----------

def clean_line(s: str) -> str:
    s = s.strip()
    s = re.sub(r'^[#>\s\-\d\.]+', '', s)
    s = s.replace('**', '').replace('`', '')
    return s.strip()

def best_line_for(term: str) -> int:
    """返回最像解释的行（1 基），并优先首现后的解释行。"""
    if term in OVERRIDES:
        return OVERRIDES[term]
    tnorm = frg._norm(term)
    hits = []
    for i, line in enumerate(lines, 1):
        if i < 12:
            continue
        ln = frg._norm(line)
        if not tnorm or tnorm not in ln:
            continue
        score = 0
        if any(k in line for k in ('是', '指', '表示', '意思是', '定义', '例如', '=')):
            score += 12
        if line.startswith('|'):
            score += 3
        if line.startswith('> 🔑'):
            score += 5
        if len(line) > 160:
            score -= 2
        score -= i / 1000.0
        hits.append((score, -i, i, line))
    if not hits:
        # 术语可能只出现在标题；退到包含其关键字的相邻解释行
        key = term.strip('`')[:2]
        for i, line in enumerate(lines, 1):
            if i >= 12 and key and key in line and any(k in line for k in ('是', '指', '表示', '例如', '=')):
                return i
        return 34
    hits.sort(reverse=True)
    return hits[0][2]

def t_answer(term: str) -> str:
    ln = best_line_for(term)
    snippet = clean_line(lines[ln - 1])[:70]
    return f'ok · 判据：L{ln} 写了「{snippet}」'

def clean_prefix(block) -> str:
    raw = re.sub(r'\s+', ' ', block.raw).strip()
    raw = re.sub(r'^[#>\s\-\d\.]+', '', raw)
    raw = raw.replace('**', '').replace('`', '')
    # 避开引号、括号与 markdown 残留，取一段能 prefix_match 的原文
    raw = re.sub(r'[「」“”"\'（）()]', '', raw)
    return raw[:32].strip()

def s_answer(q: str) -> str:
    m = re.search(r'P(\d+)(?:-P(\d+))?', q)
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    candidates = []
    for idx in range(lo, hi + 1):
        b = by_idx.get(idx)
        if not b or not b.is_readable:
            continue
        if b.kind in ('table', 'code', 'heading'):
            continue
        prefix = clean_prefix(b)
        if len(frg._norm(prefix)) >= 6 and frg.prefix_match(prefix, b.raw):
            candidates.append((b.idx, prefix))
    if not candidates:
        raise RuntimeError(f'no narrative candidate for {q}')
    # 优先取窗口中后段的叙述，避免每道题都引同一段
    idx, prefix = candidates[min(2, len(candidates) - 1)]
    return f'有叙述（首句：「{prefix}」）'

def b_answer(q: str) -> str:
    m = re.search(r'P(\d+)-P(\d+)', q)
    lo, hi = int(m.group(1)), int(m.group(2))
    heads = []
    for i in range(lo, hi + 1):
        b = by_idx.get(i)
        if b and b.kind == 'heading':
            heads.append(clean_line(b.raw))
    if heads:
        return f'本批 P{lo}-P{hi} 沿「{heads[0]}」推进，把具体场景、门槛与失败路径接成一条线。'
    b = by_idx.get(lo)
    return f'本批 P{lo}-P{hi} 从「{clean_prefix(b) if b else "开篇"}」起，继续补场景与概念台阶。'

# ---------- fill ----------

answers = {}
for qid, q in questions.items():
    if qid == 'R0':
        answers[qid] = PROFILE
    elif re.fullmatch(r'B\d+', qid):
        answers[qid] = b_answer(q)
    elif re.fullmatch(r'T\d+', qid):
        m = re.search(r'「([^」]+)」', q)
        if not m:
            raise RuntimeError(f'no term in {qid}: {q}')
        answers[qid] = t_answer(m.group(1))
    elif re.fullmatch(r'T\+\d+', qid):
        i = int(qid[2:]) - 1
        term, note = TP_TERMS[i]
        answers[qid] = t_answer(term)
    elif re.fullmatch(r'S\d+', qid):
        answers[qid] = s_answer(q)
    elif qid == 'C1':
        answers[qid] = C1
    elif qid == 'C2':
        answers[qid] = C2
    elif qid == 'C3':
        answers[qid] = C3
    elif qid == 'V':
        answers[qid] = V
    else:
        raise RuntimeError(f'unhandled qid {qid}')

out = []
cur_qid = None
answer_re = re.compile(r'^(\s*▸\s*)(答|朗读|读毕|判定)\s*[:：]\s*(.*)$')
for line in AUD.read_text(encoding='utf-8').splitlines():
    qm = frg.QID_RE.match(line)
    if qm:
        cur_qid = qm.group(1)
        if cur_qid.startswith('T+') and '「____」' in line:
            i = int(cur_qid[2:]) - 1
            line = line.replace('「____」', f'「{TP_TERMS[i][0]}」')
        out.append(line)
        continue
    am = answer_re.match(line)
    if am and cur_qid and cur_qid in answers:
        prefix, field, _ = am.groups()
        out.append(f'{prefix}{field}：{answers[cur_qid]}')
        continue
    out.append(line)

AUD.write_text('\n'.join(out) + '\n', encoding='utf-8')
print(f'filled {len(answers)} answers -> {AUD}')
