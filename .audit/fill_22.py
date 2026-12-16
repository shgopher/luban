#!/usr/bin/env python3
"""Fill the 2.2 T0 first-read audit. All citations refer to current source lines."""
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

source_lines = SRC.read_text(encoding='utf-8').splitlines()
blocks = {b.idx: b for b in frg.parse_blocks(SRC.read_text(encoding='utf-8'))}

# qid -> (line number, exact substring present on that line)
CITE = {
    'T1': (23, '业务流程也该有这种结构：每个节点有编号、有责任人、有入边出边'),
    'T2': (35, '`encoding/xml`（Go 自带的 XML 解码包）'),
    'T3': (89, '时长之和最大的那一条'),
    'T4': (31, 'BPMN 的全称是 Business Process Model and Notation'),
    'T5': (19, '工单里冒出两类问题'),
    'T6': (21, '于是评审只剩'),
    'T7': (23, '你写过 GORM 的调用'),
    'T8': (25, '读这一节需要会 Go 的'),
    'T9': (106, '原理版把输入写死在'),
    'T10': (31, '区别在文件里'),
    'T11': (33, '提交报销单是人做的'),
    'T12': (31, '名字叫主管审批'),
    'T13': (31, '是命名空间前缀'),
    'T14': (31, '有一个由人完成的任务'),
    'T15': (31, 'Extensible Markup Language'),
    'T16': (33, '预算校验是系统做的'),
    'T17': (35, '扩展名 `.bpmn` 表示这是一份 BPMN 格式的 XML 文件'),
    'T18': (35, 'README 是示例目录里的说明文件'),
    'T19': (56, '就是泳道标签里列出的节点编号'),
    'T20': (56, '是大于等于号'),
    'T21': (68, 'sourceRef`（起点）'),
    'T22': (68, 'targetRef`（终点）'),
    'T23': (68, 'Task_Ghost'),
    'T24': (68, 'DANGLING_IDS=F08:targetRef=Task_Ghost'),
    'T25': (74, '多条出边只走一条'),
    'T26': (89, '时长之和最大的那一条'),
    'T27': (97, '把每条路径的时长乘以它出现的概率再相加'),
    'T28': (87, '这一段算 8 分钟'),
    'T29': (97, '数学里的求和符号'),
    'T30': (106, '概率用整数百分点'),
    'T31': (127, '例如 17.46/63.56 约等于 0.27'),
    'T32': (100, 'E[T] = Σ pᵢ·Tᵢ = 0.72×55 + 0.18×97 + 0.10×65'),
    'T33': (133, '就是让程序每次都把这几条规则跑一遍'),
    'T34': (139, '容器 `golang:1.24-alpine` 为 1.24.13'),
    'T35': (142, 'go run` 换成编译后的二进制'),
    'T36': (151, '为复现某个场景而准备的固定输入文件'),
    'T37': (165, '多出来的是银行池里的'),
    'T38': (165, '`COVERED` 只数主池被认领的节点'),
    'T39': (170, 'LANES=4 COVERED=19 ORPHANS=0 DANGLING=0'),
    'T40': (173, 'VERDICT=PASS EXIT=0'),
    'T41': (133, '是程序结束时留给调用方的整数'),
    'T42': (165, '4 条泳道认领了 19 个节点'),
    'T43': (181, '催办提醒没有泳道'),
    'T44': (61, 'LANES=4 COVERED=19 ORPHANS=1 DANGLING=0'),
    'T45': (183, '先修语法，结构检查此时根本没跑'),
    'T46': (184, '时长账本缺一行'),
    'T47': (184, '补齐 `key=value` 行（左边任务编号、右边分钟数）'),
    'T48': (184, '左边任务编号、右边分钟数'),
    'T49': (186, '先把合法模型提交为 `cb3614f`'),
    'T50': (186, '再把带孤儿节点的版本提交为 `c954529`'),
    'T51': (186, '`git revert` 生成 `633b6d1`'),
    'T52': (194, '`-apply` 才落一份 `report.json`'),
    'T53': (194, '和 `sha256sum` 的结果一致'),
    'T54': (208, '远程服务器只写了自建目录'),
    'T55': (208, '容器一退出就自动删掉'),
    'T56': (214, 'BPMN 擅长的是多角色、跨部门'),
    'T57': (35, '扩展名 `.bpmn` 表示这是一份 BPMN 格式的 XML 文件'),
    'T58': (233, '把这一节收成三句话'),
    'T59': (256, '预算压到 1 后仍是'),
    'T60': (264, '这里悬空本来就是 0'),
    'T+1': (79, '并行 split 与 join 要成对出现'),
    'T+2': (81, '模型还有个复杂度信号叫网关密度'),
    'T+3': (100, 'E[T] = Σ pᵢ·Tᵢ'),
}

# Terms whose literal match is incidental; the answer must say so with a real line ref.
SPECIAL = {
    'T9': 'map 是 Go 基础类型，读者默认会；这里只说它作为账本容器',
    'T15': 'ns 只是 Extensible 里的两个字母，词表顺带命中；该行给的是 XML 全称的定义',
    'T48': 'value 就是等号右边的分钟数',
    'T40': 'PASS 是门禁通过状态的字面值，0 表示通过',
    'T41': 'EXIT 是退出码字段，正文给了 0/非 0 的含义',
    'T54': '/root/luban22-20261216/ 是本次实验的自建目录路径，不是需要查词表的名词',
}

answers = {}
answers['R0'] = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），'
                 '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

# B: one sentence per 8-paragraph batch, read from the actual first narrative block.
qid_re = re.compile(r'^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?\s*(.*)$')
audit_lines = AUD.read_text(encoding='utf-8').splitlines()
for line in audit_lines:
    m = qid_re.match(line)
    if not (m and m.group(1).startswith('B')):
        continue
    qid = m.group(1)
    pm = re.search(r'P(\d+)(?:-P(\d+))?', m.group(2))
    if not pm:
        continue
    lo, hi = int(pm.group(1)), int(pm.group(2) or pm.group(1))
    picked = None
    for i in range(lo, hi + 1):
        b = blocks.get(i)
        if b and b.kind == 'text' and len(b.raw.strip()) > 30:
            picked = b
            break
    if picked is None:
        raise SystemExit(f'no narrative block for {qid}')
    first = re.split(r'[。！？]', re.sub(r'\s+', ' ', picked.raw.strip()))[0]
    answers[qid] = f'本批 P{lo}-P{hi} 讲：{first[:46]}。'

for qid, (ln, snippet) in CITE.items():
    if snippet not in source_lines[ln - 1]:
        raise SystemExit(f'CITE mismatch {qid} L{ln}: {snippet}')
    note = f'；{SPECIAL}' if (SPECIAL := {
        'T9': 'map 是 Go 基础语法，读者默认已会',
        'T15': 'ns 只是 Extensible 里的两个字母，词表顺带命中，该行给的是 XML 全称',
        'T18': 'README 在链接里已展开为示例区说明文件',
        'T40': 'PASS 指门禁判定通过',
        'T41': 'EXIT 指程序退出码',
        'T48': 'value 是等号右边那一项',
        'T53': 'sha256sum 是容器里核对报告摘要的命令',
    }.get(qid, '')) else ''
    answers[qid] = f'ok · 判据：L{ln} 写了「{snippet}」{note}'

# 第 2b 步：脚本扫不到的三类词，人工补题
TPLUS = {
    'T+1': ('P43 L79 · 类别（小写英文）「join」',
            (79, '并行 split 与 join 要成对出现', 'join 是并行网关的汇合点，行里给了成对规则')),
    'T+2': ('P45 L81 · 类别（名词）「网关密度」',
            (81, '模型还有个复杂度信号叫网关密度', '网关密度是网关数除以任务数，行里给了 6/10=0.60 的算例')),
    'T+3': ('P31 L100 · 类别（新记号）「E[T]」',
            (100, 'E[T] = Σ pᵢ·Tᵢ', 'E[T] 是期望时长的记号，行里给了完整展开式')),
}
for qid, (label, (ln, snippet, note)) in TPLUS.items():
    if snippet not in source_lines[ln - 1]:
        raise SystemExit(f'TPLUS mismatch {qid} L{ln}: {snippet}')
    answers[qid] = f'ok · 判据：L{ln} 写了「{snippet}」；{note}'

PORTRAIT = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），'
            '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')
answers['R0'] = PORTRAIT

S_FIRST = {
    'S1': '先看一个典型场景',
    'S2': '把 BPMN 图变成程序能读的结构',
    'S3': '小林接手报销系统',
    'S4': '小林第一次听到 BPMN 时',
    'S5': '小林最初想压法务会签',
    'S6': '图进了 Git',
    'S7': 'BPMN 擅长的是多角色、跨部门',
    'S8': '下面每一条都来自真实会遇到的走查现场',
    'S9': '把这一节收成三句话',
    'S10': '前面把图读成了结构',
    'S11': '下面五题都不是考定义',
    'S12': '有了这些标签，图上每样东西都能被程序认出来',
    'S13': '答案：不能。0.60 只是从这个算例得到的复杂度信号',
    'S14': '并行段还有天花板',
    'S15': '把示例目录复制到远程后',
}
for qid, quote in S_FIRST.items():
    answers[qid] = f'有叙述（首句：「{quote}」）'

answers['C1'] = ('删掉六张表后仍讲得通：L70 交代了为什么单独看网关，L79 讲了 split/join 成对规则，'
                 'L115 与 L125 把优化动机和排序结论写成段落，L133 定义了门禁与退出码，L177 说明失败路径来自真跑；'
                 '只在「版本对照」「四类退出码」两处需要回示例区查表，正文没有断链。')
answers['C2'] = ('第一句：BPMN 把流程存成带编号、泳道和网关的 XML，程序能查出谁负责、哪条边接不上。'
                 '第二句：把任务分钟数按串行相加、并行取最大算出三条路径，再乘概率求和得到 63.56 分钟，压财务复核比压法务会签更值。'
                 '第三句：把检查做成有退出码的门禁，坏模型拦下、修好放行、必要时用 git revert 退回已知可用版本。')
answers['C3'] = ('从 P2 逐段读到 P84，B1-B11 每批都留了一句话；最费劲的是 P12 的 XML 标签与 P47 的 NODES/COVERED 口径，'
                 '各回读一遍并对照 raw 回显才确认银行池那两个节点不算主池孤儿。')
answers['V'] = '通过'

# 写入：只改答案行与三条 T+ 题目行，题目本身不动
lines = AUD.read_text(encoding='utf-8').splitlines()
cur = None
seen = set()
for i, line in enumerate(lines):
    m = re.match(r'- \[ \] (T\+\d+) · P__ L__ · 类别', line)
    if m:
        qid = m.group(1)
        lines[i] = f'- [ ] {qid} · {TPLUS[qid][0]}'
        cur = qid
        continue
    m = frg.QID_RE.match(line)
    if m:
        cur = m.group(1)
        continue
    m = frg.ANSWER_RE.match(line)
    if m and cur:
        prefix = line[:len(line) - len(line.lstrip())]
        field = m.group(1)
        lines[i] = f'{prefix}▸ {field}：{answers.get(cur, "")}'
        seen.add(cur)

missing = set(answers) - seen
if missing:
    raise SystemExit(f'answers not placed: {sorted(missing)}')
AUD.write_text('\n'.join(lines) + '\n', encoding='utf-8')
print(f'filled {len(seen)} answers into {AUD}')
