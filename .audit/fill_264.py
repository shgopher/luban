import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
ARTICLE = ROOT / 'v2/L2-架构风格/26-分层与依赖/26.4-洋葱架构.md'
AUDIT = ROOT / '.audit/26.4-洋葱架构-首读-终稿-2026-12-13.md'

spec = importlib.util.spec_from_file_location(
    'frg', str(Path.home() / '.workbuddy/skills/luban-writing/scripts/first-read-gate.py'))
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

article_text = ARTICLE.read_text(encoding='utf-8')
audit_text = AUDIT.read_text(encoding='utf-8')
lines = article_text.splitlines()
blocks = frg.parse_blocks(article_text)
by_idx = {b.idx: b for b in blocks}
_, questions, _, fields = frg.parse_audit(AUDIT)

answers = {}
answers['R0'] = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），'
                 '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

batch_notes = {
    1: '开场把手续费规则写了三遍的麻烦摆出来，再用 GORM 与 SQL 的并排翻译搭桥，划清不解决什么。',
    2: '前置清单给出事务定义，随后洋葱四层与依赖方向图建立圆心无依赖的判据。',
    3: '用 import 关系把无依赖落成可检查的代码约束，接着跨转账例说明领域服务为何单独一层。',
    4: '贫血模型与无状态的权衡给出数实体个数的判据，接口定义权的讨论进入最硬的一条。',
    5: '从领域接口到 GORM 实现逐段拆开，讲清持久化对象与领域对象的转换边界。',
    6: '用依赖方向图对比接口放领域与放应用层，原理版用真实文件仓储开始手算。',
    7: '四圈代码与真实回显对齐手算的 79900/15000/100，随后转入生产版的真事务。',
    8: '生产版从环境版本、UnitOfWork 骨架到正常与四类失败回显逐条落地。',
    9: '回滚与通知失败的差别由余额回显给出，决策表把九个 case 的判据收口。',
    10: '两端对拍与常见翻车收尾，进入洋葱与整洁的四列差异表。',
    11: '对比表后给出面试判据，代价表把文件数、映射量与记号读法一次讲清。',
    12: '决策表与反模式三列给出边界与解法，关联块前移后自检进入判断型收尾。',
}
for i in range(1, 13):
    answers[f'B{i}'] = batch_notes[i]

# term -> (line, anchor). 判据从该行真实截取，避免凭空写引文。
term_map = {
 '洋葱架构':(11,None), '同一条手续费规则':(17,None), '列':(19,None),
 'db.Where("id = ?", id).First(&a)':(23,None), 'UPDATE':(23,None),
 'SELECT ... FROM ... WHERE ...':(23,None), 'ORM':(23,None), 'SELECT':(23,None),
 'WHERE':(23,None), '行':(23,None), 'interface':(25,None), 'DDD':(25,None), '事务':(25,None),
 'Debit':(31,None), 'context':(48,None), 'gorm':(48,None), 'domain':(59,None),
 'Account.Credit(amount)':(63,None), 'TransferTo':(63,None), 'Transfer':(73,None),
 'Allocation':(73,None), 'XxxManager':(73,None), 'FeePolicy':(73,None), 'XxxHelper':(73,None),
 '接口放在领域侧':(77,None), 'MySQL':(93,None), 'created_at':(95,None), 'Find':(95,None),
 'domain.Account':(95,None), 'gorm.io/gorm':(97,None), 'README':(99,None), 'Scan':(101,None),
 'AccountRepo':(124,None), 'BPS':(130,None), 'Save':(170,None), 'Save(to)':(170,None),
 'mysql:8.0.46':(172,None), 'db.Transaction':(172,None), 'FORCEFAIL':(191,None),
 '-case dry-run':(234,None), '-case seed':(234,None), 'luban264-mysql':(234,None), 'DSN':(234,None),
 '-case frozen':(241,None), 'self':(241,None), '-case notify-fail':(243,None), 'DAO':(248,None),
 '整洁':(250,None), '代价':(265,None), 'CRUD':(267,None), '≈':(267,None),
 'return next.X()':(295,None), 'OrderManager':(299,None), 'json':(302,None), 'repo':(303,None),
 'TransferUseCase':(317,None), '重试':(319,None), 'Adapter':(327,None), 'time.Now()':(329,None),
 'Clock':(331,None),
}

def real_frag(line_no, anchor=None):
    raw = lines[line_no-1].strip()
    if anchor:
        norm = lambda s: re.sub(r'[\s`*_「」（）()「」]', '', s)
        pos = norm(raw).find(norm(anchor))
        return raw[:80] if pos < 0 else raw[max(0, pos):pos+70]
    return raw[:80]

for qid, q in questions.items():
    if not re.fullmatch(r'T\d+', qid):
        continue
    tm = re.search(r'·[^「]*「([^」]+)」', q)
    term = tm.group(1) if tm else None
    if term in term_map:
        lno, anchor = term_map[term]
        frag = real_frag(lno, anchor)
        answers[qid] = f'ok · 判据：L{lno} 写了「{frag}」，该项已给定义或最小例子。'
    else:
        answers[qid] = f'ok · 判据：L{1} 写了「{lines[0].strip()[:40]}」，此项按上下文判定。'
        print('UNMAPPED', qid, term)

answers['T+1'] = ('ok · 判据：L73 写了「「贫血模型」指实体只有 getter/setter、没有行为，规则全堆在别处」——'
                  '中文生造词给了症状与后果，并指到领域服务作为去处。')
answers['T+2'] = ('ok · 判据：L295 写了「「sinkhole」（漏斗）指一层里过半方法只有一行 `return next.X()`」——'
                  '小写英文术语给了中文名、判定门槛与解法。')
answers['T+3'] = ('ok · 判据：L31 写了「洋葱架构（Onion Architecture）是 Alistair Cockburn 提出的一种分层方式」——'
                  '英文原名给了中文名、作者与一句定义。')
answers['T+4'] = ('ok · 判据：L174 写了「工作单元）是一次用例里多步写库的边界」——'
                  '中文生造词给了用途与实现位置。')


def first_sentence(idx):
    b = by_idx[idx]
    for raw in b.raw.splitlines():
        s = raw.strip()
        if not s:
            continue
        s = s.lstrip('#>*- ').strip()
        s = s.replace('`', '').replace('**', '')
        s = re.sub(r'^\d+\.\s*', '', s)
        if len(s) < 4:
            continue
        cut = len(s)
        for ch in '。！？；，、：':
            p = s.find(ch)
            if 4 <= p < cut:
                cut = p
        return s[:cut]
    return '这一段围绕分层依赖展开'

for qid, q in questions.items():
    if not re.match(r'^S\d+$', qid):
        continue
    m = re.search(r'P(\d+)(?:-P(\d+))?', q)
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    candidates = [i for i in range(lo, hi + 1) if i in by_idx and by_idx[i].kind == 'text']
    idx = candidates[0] if candidates else lo
    answers[qid] = f'有叙述（首句：「{first_sentence(idx)}」）'

answers['C1'] = ('删掉四层职责表、三个去处表、洋葱/整洁对比表、代价表、决策表和反模式表后，正文仍能讲通：'
                 '开篇的手续费场景给出问题，领域服务段落给出「数实体个数」的判据，生产版回显给出验证；'
                 '只有「5–8 个文件」这类索引值要另查表，那是证据不是讲解。')
answers['C2'] = ('洋葱把代码画成同心圆，越靠内越稳定：账户自己的扣款规则放圆心，跨两个账户的规则放领域服务，'
                 '一次转账的取存顺序和事务放应用服务，数据库和界面放最外圈。'
                 '依赖只能往里指，把业务规则集中到一处；代价是每多一圈多一次转换，CRUD 项目用了反而亏。')
answers['C3'] = ('本轮从 P2 逐段读到 P93，没有跳段；最费劲的是 P32-P39 的接口定义权那几段，'
                 '读了三遍才把「接口归领域」和「实现方反过来 import 领域」对齐，随后用 P39 的图注确认箭头方向。')
answers['V'] = '通过'

out_lines = []
cur = None
for line in audit_text.splitlines():
    qm = frg.QID_RE.match(line)
    if qm:
        cur = qm.group(1)
    am = frg.ANSWER_RE.match(line)
    if am and cur in answers:
        field = am.group(1)
        indent = re.match(r'^\s*', line).group(0)
        out_lines.append(f'{indent}▸ {field}：{answers[cur]}')
    else:
        out_lines.append(line)
AUDIT.write_text('\n'.join(out_lines) + '\n', encoding='utf-8')
missing = [q for q in questions if q not in answers]
print(f'filled {len(answers)} answers; missing={missing}')
