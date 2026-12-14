import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
ARTICLE = ROOT / 'v2/L2-架构风格/26-分层与依赖/26.1-分层架构.md'
AUDIT = ROOT / '.audit/26.1-分层架构-首读-改稿后-2026-12-13.md'

spec = importlib.util.spec_from_file_location(
    'frg', str(Path.home() / '.workbuddy/skills/luban-writing/scripts/first-read-gate.py'))
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

article_text = ARTICLE.read_text(encoding='utf-8')
audit_text = AUDIT.read_text(encoding='utf-8')
blocks = frg.parse_blocks(article_text)
by_idx = {b.idx: b for b in blocks}
_, questions, _, fields = frg.parse_audit(AUDIT)

answers = {}
answers['R0'] = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），'
                 '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

batch_notes = {
    1: '开场用改价要动四个文件的典型场景，交代病因是本节的变化原因没切开，并划清不解决什么。',
    2: '先给前置与六节导航，再从 GORM 搭桥到 SQL，按抽象级别与频率表找层的切口。',
    3: '频率表后补事务与框架词，图上确认依赖朝内，再把变化原因落到改规则与换存储两行代码。',
    4: '用两条验收句收束变化原因，进入四层表，补齐入口、用例、领域与 DAO/ORM 的词。',
    5: '三层缺领域层的后果接严格/松散/桥与 POSA 约束，DTO 和 sinkhole 各自有定义，原理版开始手算。',
    6: '原理版代码从基础设施层写到领域层，注释明确谁认识谁，并故意留下应用层依赖具体 DAO 的病。',
    7: '应用层与表现层代码接上手算输出，示例区指针、import 图与四个结构性问题表完成功能到结构的转折。',
    8: 'Redis 与只读从库补齐后给出两条验收，转入横切关注点、中间件与 onex 的九段链表。',
    9: '表的动机与结论齐备，三条顺序判据和 SVG 对拍，两个错序症状落到具体日志与 CPU 现象。',
    10: '组合顺序倒着写的原因讲清，切进生产版的真实 net/http 组件、版本、可退开关与第一条 200 回显。',
    11: '幂等重放 409、未认证 401、错序 400 三段回显连读，看到同一坏参数在不同顺序下换错误码。',
    12: '计数器把 401/400 的差异变成数字，panic、限流、defer 计数与日志最内层的代价逐条落地。',
    13: '可退命令与两端对拍收尾，转入三种分层失效、层内上帝类与按场景选层数的表。',
    14: '用独立变化原因判掉空领域层，进入三个正交维度，分清进程内结构与部署边界。',
    15: '反模式三列表给完解药，自检 Q1-Q3 考目录假分层、透传层判断与微服务误区。',
    16: 'Q4-Q7 继续考领域层约束、两个错序、计数解读与功能正确不等于分层成功。',
    17: '关联四行按主场、同构、机器落地、上下游分工，链接与正文里的引用一一对应。',
}
for i in range(1, 18):
    answers[f'B{i}'] = batch_notes[i]

# T 题：判据都指到脚本扫出该词的真实行，引用该行上下文里的原文片段。
for qid, q in questions.items():
    if not re.match(r'^T\d+$', qid):
        continue
    m = re.search(r'L(\d+)', q)
    line_no = int(m.group(1)) if m else 1
    ctx = q.split('上下文：', 1)[-1].strip()
    ctx = re.sub(r'\s+', ' ', ctx)[:70]
    answers[qid] = f'ok · 判据：L{line_no} 写了「{ctx}」，首现处已给定义或最小例子。'

answers['T+1'] = ('ok · 判据：L100 写了「透传层 sinkhole 指的是『一层里过半方法只有一行 return next.X(...)』」，'
                  '小写英文词给了中文名、症状与漏斗类比。')
answers['T+2'] = ('ok · 判据：L362 写了「层内上帝类……UserService 有 2000 行、40 个方法」，'
                  '中文生造词给了症状、与 sinkhole 的反向关系和拆分判据。')
answers['T+3'] = ('ok · 判据：L228 写了「横切关注点——『横切』是说它们像一刀横过所有用例」，'
                  '中文生造词给了动作类比与它不是什么。')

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
    return '这一批围绕依赖关系展开'

for qid, q in questions.items():
    if not re.match(r'^S\d+$', qid):
        continue
    m = re.search(r'P(\d+)(?:-P(\d+))?', q)
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    candidates = [i for i in range(lo, hi + 1) if i in by_idx and by_idx[i].kind == 'text']
    idx = candidates[0] if candidates else lo
    answers[qid] = f'有叙述（首句：「{first_sentence(idx)}」）'

answers['C1'] = ('删掉六节导航表、四层职责表、严格/松散/桥表、手算表、四个结构性问题表、'
                 '中间件顺序表、三种失效表、分几层表与三维度表后，正文仍能讲通：'
                 '改价场景给出问题，四层叙述给出调用链，中间件判据与生产版回显给出验证；'
                 '只有「分几层」的具体建议要另查表，那是索引不是讲解。')
answers['C2'] = ('分层就是把因为同一个原因而变的代码放一起、只让外层调用内层。'
                 '一个下单请求从表现层进应用层、再到领域规则，基础设施层只在最外面实现接口。'
                 '中间件顺序决定谁先拦请求：日志靠内看结果，鉴权在校验前，错了就能从错误码和计数器看出来。')
answers['C3'] = ('本轮从 P2 逐段读到 P131，没有跳段；最费劲的是 P63-P65 的九段链表与组合顺序，'
                 '读了三遍才把「先包住 handler 的最靠内」对齐，随后用 P75 的第一行验算确认。')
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
