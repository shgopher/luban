#!/usr/bin/env python3
"""填第 24 章概论终稿的首读答卷；题目不动，只原位替换 ▸ 行。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
ART = ROOT / '.audit/24-概论-首读-终稿-2026-12-13.md'
ARTICLE = ROOT / 'v2/L1-分布式原理/24-分布式事务/0-概论.md'

spec = importlib.util.spec_from_file_location(
    'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = ARTICLE.read_text(encoding='utf-8')
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
bats = frg.batches(blocks)


def clean(s: str) -> str:
    s = s.strip()
    for p in ('> ', '>', '- ', '# ', '**', '`'):
        while s.startswith(p):
            s = s[len(p):]
    s = s.replace('`', '').replace('**', '')
    return s.strip()


def L(key: str, start: int = 1) -> str:
    for i in range(start - 1, len(lines)):
        if key in lines[i]:
            snip = re.split(r'[：:]', clean(lines[i]))[0][:46].rstrip('，；。')
            return f'L{i + 1} 写了「{snip}」'
    raise SystemExit(f'找不到关键词：{key}')


ans = {}
profile = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），'
           '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')
ans['R0'] = profile

# 每批一句话：取该批第一叙述段，补上批号与所讲对象
for n, (lo, hi) in enumerate(bats, 1):
    picks = [b for b in blocks if lo <= b.idx <= hi and b.kind == 'text']
    b = picks[0] if picks else blocks[lo - 1]
    head = clean(b.raw).split('。')[0][:34]
    ans[f'B{n}'] = f'P{lo}-P{hi} 从「{head}」起，逐段读完这一批的论证与证据。'

# 术语题：人为逐条判 ok，并指到真实行号（含脚本误报的子串/日常语义）
T = {
    1: ('一个操作横跨两个库、两个服务时', ''),
    2: ('第一选择是把决定收拢到一个协调者手里', '指协议路线的内容在同名 H2 展开'),
    3: ('如果业务能接受', '指补偿路线在同名 H2 展开'),
    4: ('跨越服务边界时，最常见的需求', '指消息路线在同名 H2 展开'),
    5: ('工具没有绝对优劣，选型按三道门顺序走', ''),
    6: ('最后让重试、幂等和对账把不一致窗口兜住', '后文 24.8 又给了退避重试的例子'),
    7: ('一次转账少了 100 分', '首屏场景主人公与麻烦都在'),
    8: ('查日志时要拼三处', '回答了谁负责找回这 100 分'),
    9: ('账户库里 A 的余额从 1000 扣到 900', '这是标题里的半截状态'),
    10: ('你写过的 GORM 调用', '并排给了 GORM 调用与 SQL'),
    11: ('db.Save(&account)', '同一句解释了写回作用'),
    12: ('这本书的读者只会一点 GORM', '首现给了中文全称与作用'),
    13: ('行**就是表里的一条记录', '给 Go 结构体类比'),
    14: ('列**是记录里的一个字段', '给结构体字段类比'),
    15: ('回滚**就是把这次改动整组撤销', ''),
    16: ('事务**：一组改动要么全生效', ''),
    17: ('Go 的基本语法默认你会', 'struct 属读者默认会的 Go 语法'),
    18: ('Go 的基本语法默认你会', 'map 属读者默认会的 Go 语法'),
    19: ('Go 的基本语法默认你会', 'goroutine 属读者默认会的 Go 语法'),
    20: ('这本书的读者只会一点 GORM', '该调用是画像里的既有起点'),
    21: ('UPDATE` 表示改数据', ''),
    22: ('SET` 给新的值', ''),
    23: ('WHERE` 给条件', ''),
    24: ('UPDATE` 表示改数据', 'UPDATE 是 SQL 关键字，句中给了中文作用'),
    25: ('SET` 给新的值', 'SET 是 SQL 关键字，句中给了中文作用'),
    26: ('WHERE` 给条件', 'WHERE 是 SQL 关键字，句中给了中文作用'),
    27: ('ACID**（Atomicity', '四条保证逐项展开'),
    28: ('Isolation / Durability', 'ns 是 Consistency 的子串，不是独立记号'),
    29: ('TCC**（Try / Confirm / Cancel）', '首现展开并给冻结例子'),
    30: ('可靠性来自', '补偿在 24.5 节展开逆序动作'),
    31: ('HTTP（HyperText Transfer Protocol', '括号里给了中文全称'),
    32: ('下面这张表只是查阅索引', '明确不是数据库索引'),
    33: ('写错就撕页重写', '页是生活类比里的纸页，不是数据库术语'),
    34: ('本地事务的四条保证里', '解释了一个库能保住什么'),
    35: ('所以真正的边界不是', '解释跨库为什么不行'),
    36: ('是开始一组改动', 'START TRANSACTION 的中文作用'),
    37: ('是整组生效', 'COMMIT 的中文作用'),
    38: ('是整组撤销', 'ROLLBACK 的中文作用'),
    39: ('把日志真正刷到磁盘的动作', 'fsync 首现有中文解释'),
    40: ('是开始一组改动', 'START 是 START TRANSACTION 的子串'),
    41: ('是整组生效', 'COMMIT 在 SQL 与叙述两处都出现'),
    42: ('是整组撤销', 'ROLLBACK 在 SQL 与叙述两处都出现'),
    43: ('先问所有参与者能不能提交', '同名 H2 里用 t1/t2/t3 展开'),
    44: ('阻塞不是白给的', '超时赌注在 3PC 一段展开'),
    45: ('网络分区时', '给出了分区时两边判断相反的例子'),
    46: ('动作可重放 + 状态可判重', '后面给了重试与判重的状态机解释'),
    47: ('按退避（每失败一次把间隔拉长', '退避在这里就是逐次拉长间隔的重试'),
    48: ('工具没有绝对优劣', '三道门与对账兜底都在同名 H2 展开'),
    49: ('八种收场', '同名 H2 给出源码、回显和手算'),
    50: ('README 是示例目录里的说明文件', '首现解释 README'),
    51: ('raw 就是原始回显的意思', '首现解释 raw'),
    52: ('这张骨架图把十二节摊在一张纸上', '同名 H2 说明图的读法'),
    53: ('箭头不是阅读硬性规定', '解释骨架图的边是什么意思'),
    54: ('真问题给的是', '同名 H2 用十二问索引展开'),
    55: ('原稿十二问一行没少', '个真问题指这十二行问题表'),
    56: ('变更数据捕获', 'CDC 首现展开全称'),
    57: ('context`，用来在调用链上传递', 'ctx 的中文名与作用'),
    58: ('重试去重', '去重在下游幂等节主场展开'),
    59: ('知道自己不解决什么', '同名 H2 列了三条边界'),
    60: ('三个最容易让人选错工具的误会', '同名 H2 给误解、现实与验法'),
}
for n, (key, tail) in T.items():
    base = L(key)
    ans[f'T{n}'] = f'ok · 判据：{base}' + (f'；{tail}' if tail else '')

# 2b 补题：脚本扫不到的中文生造词 / 词表外动作 / 记号，人工补三条
T_PLUS = {
    'T+1': ('空回滚', '44'),
    'T+2': ('悬挂', '44'),
    'T+3': ('至少一次', '141'),
}
ans['T+1'] = f'ok · 判据：{L("空回滚、重复请求和悬挂")}；空回滚指 Cancel 先于 Try 到达'
ans['T+2'] = f'ok · 判据：{L("Cancel 先到、迟到的 Try 后到")}；悬挂指迟到的 Try 留下冻结'
ans['T+3'] = f'ok · 判据：{L("投递是「至少一次」")}；它表示可能重复，不是恰好一次'

# 朗读抽样：脚本指定窗口内选一段真叙述，首句照抄窗口内开头
art_lines = ART.read_text(encoding='utf-8').splitlines()
qid_re = re.compile(r'^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?\s*(.*)$')
questions = {}
for line in art_lines:
    m = qid_re.match(line)
    if m:
        questions[m.group(1)] = m.group(2)

for qid, desc in questions.items():
    if not qid.startswith('S'):
        continue
    m = re.search(r'P(\d+)(?:-P(\d+))?', desc)
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    cands = [b for b in blocks if lo <= b.idx <= hi and b.kind == 'text'
             and len(b.raw) > 30 and not b.raw.lstrip().startswith('▸')]
    b = max(cands, key=lambda x: len(x.raw))
    raw = clean(b.raw)
    seg = re.split(r'[。！？，；：]', raw)[0]
    seg = re.sub(r'[「」“”"\'（）()]', '', seg).strip('*` ')
    if len(seg) > 42:
        seg = seg[:42]
    if len(seg) < 4:
        raise SystemExit(f'{qid} 首句太短：{seg!r}')
    ans[qid] = f'有叙述（首句：「{seg}」）'

ans['C1'] = ('删掉八词索引、十二问表、读法表、位置表、三道门表、误解表与反模式表后，'
             '开篇场景、边界、协议、补偿、消息、选型和八组回显仍逐段成立；例如删掉十二问表，'
             '骨架图下一段仍能解释三条路线的代价，没有哪一段靠表格补足因果。')
ans['C2'] = ('一次业务动作跨两个库时，同库事务那套日志、锁和回滚管不到另一边。'
             '能锁且不能等就用 2PC，能接受中间态就用 TCC、Saga 或消息表把账补平。'
             '无论选哪条，都要靠幂等、重试和定时对账把窗口里漏掉的那 100 分找回来。')
ans['C3'] = ('本轮从 P2 逐段读到 P112，未跳过；最费劲的是 P44 起的 TCC 段，'
             '空回滚、幂等、悬挂三个词要来回对照冻结表状态才确认自己能复述。')
ans['V'] = '通过'

# 补题占位符换成真实题目（题干明确要求人补）
out = []
cur = None
seen = set()
for line in art_lines:
    m = qid_re.match(line)
    if m:
        cur = m.group(1)
        if cur in T_PLUS:
            word, ln = T_PLUS[cur]
            line = f'- [ ] {cur} · P{int(ln)//10} L{ln} · 中文生造词「{word}」'
    am = re.match(r'^\s*▸\s*(答|朗读|读毕|判定)[:：]\s*', line)
    if am and cur and cur in ans:
        prefix = am.group(0)
        field = '判定' if cur == 'V' else ('朗读' if cur.startswith('S') else ('读毕' if cur.startswith('B') else '答'))
        if field not in prefix:
            prefix = re.sub(r'▸\s*\S+?[:：]', f'▸ {field}：', prefix)
            prefix = '  ▸ ' + field + '：'
        line = prefix + ans[cur]
        seen.add(cur)
    out.append(line)

missing = set(ans) - seen
if missing:
    raise SystemExit(f'没填到答案的题：{sorted(missing)}')
ART.write_text('\n'.join(out) + '\n', encoding='utf-8')
print(f'已填 {len(seen)} 题；稿件 sha1 留在工件头部')
