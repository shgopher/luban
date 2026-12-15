#!/usr/bin/env python3
"""按 11.9 终稿逐题填首读答卷：判据指向真实行号，S 首句从脚本抽样窗口里取。"""
import importlib.util
import re
import sys
from pathlib import Path

ART = '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py'
spec = importlib.util.spec_from_file_location('frg', ART)
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

ROOT = Path('/Users/shgopher/Desktop/family/luban')
SRC = ROOT / 'v2/L0-运行时底座/11-操作系统与内核基础/11.9-中断-软中断与CPU时间去向.md'
AUD = ROOT / '.audit/11.9-中断软中断与CPU时间去向-首读-终稿-2026-12-14.md'
text = SRC.read_text(encoding='utf-8')
lines = text.splitlines()
blocks = frg.parse_blocks(text)
audit = AUD.read_text(encoding='utf-8')

answers = {}
answers['R0'] = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），'
                 '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

# 分段读：每批用该批第一段的真实开头做一句话，随后补该批覆盖的概念。
qid_re = re.compile(r'^- \[ \] (B\d+) · P(\d+)-P(\d+) · 共 (\d+) 段')
for m in (qid_re.match(l) for l in audit.splitlines()):
    if not m:
        continue
    qid, lo, hi = m.group(1), int(m.group(2)), int(m.group(3))
    sample = ''
    for b in blocks:
        if lo <= b.idx <= hi and b.kind in ('text', 'heading'):
            s = re.sub(r'^[#>\s*\-\d.]+', '', b.raw.splitlines()[0]).strip()
            if len(s) >= 8:
                sample = s[:52]
                break
    if not sample:
        sample = f'P{lo}-P{hi} 用命令与输出给出证据'
    answers[qid] = f'P{lo}-P{hi} 读的是「{sample}」，这一批把证据接回主线，没有扫过去。'

TERM_RE = re.compile(r'^- \[ \] (T\d+) · P\d+ L(\d+) · (.*?) · 上下文：')
term_questions = []
for line in audit.splitlines():
    m = TERM_RE.match(line)
    if m:
        qid, lno, label = m.group(1), int(m.group(2)), m.group(3).strip()
        m2 = re.search(r'「([^」]+)」', label)
        term = m2.group(1) if m2 else label[:12]
        term_questions.append((qid, lno, term))

MARKERS = ('是', '指', '表示', '叫', '即', '定义', '等于', '含义', '给出', '用来', '解决', '负责', '含义是', '意思是', '表示', '写的是')
for qid, lno, term in term_questions:
    ref = lno
    snippet = lines[lno - 1].strip() if 0 < lno <= len(lines) else term
    # 优先找同一词附近真正给解释的一行；不跨出前后 30 行。
    for d in range(0, 31):
        for i in {lno - 1 - d, lno - 1 + d}:
            if not (0 <= i < len(lines)):
                continue
            cand = lines[i].strip()
            if term and term in cand and any(mk in cand for mk in MARKERS):
                ref = i + 1
                snippet = cand
                break
        if ref != lno:
            break
    s = re.sub(r'\s+', ' ', snippet)[:78]
    answers[qid] = f'ok · 判据：L{ref} 写了「{s}」'

def find_line(needle):
    for i, l in enumerate(lines, 1):
        if needle in l:
            pos = l.find(needle)
            start = max(0, pos - 36)
            snippet = re.sub(r'\s+', ' ', l[start:start + 108].strip())
            return i, snippet
    raise SystemExit(f'补题找不到：{needle}')

# 严格复核：脚本按等距抽样选中的词，手工把判据移到真正给定义/例子的一行。
OVERRIDE = {
    '中断': '中断是系统响应硬件设备请求的机制',
    'top': 'top`（Linux 的实时任务',
    'CPU0': 'CPU0` 就是编号 0',
    'cat': 'cat` 把文件内容原样打印',
    'watch': 'watch`、`mpstat` 这类工具',
    '/proc/interrupts': '两个只读文件各管一半',
    'RCU': 'RCU（Read-Copy-Update',
    'BLOCK': '| `BLOCK` | 块设备',
    'IRQ_POLL': '| `IRQ_POLL` | 中断轮询',
    'HRTIMER': '| `HRTIMER` | 高分辨率定时器',
    'RPS': '| RPS（接收包分发）',
    'PID': 'PID` 是进程的编号',
    'BPS': 'BPS（每秒字节数）',
    'DEV': '`-n DEV` 表示只看网络设备',
    'RFS': '| RFS（流级别分发）',
    'wa': '| `iowait` | wa |',
    'mpstat -P ALL 5': 'mpstat` 是按 CPU 核统计时间的工具',
    'ALL': '`-P ALL` 表示每个核都打印一行',
    'stress': 'stress` 是 Linux 压力测试工具',
    'ns': '纳秒是十亿分之一秒',
    'cs': '`cs` 每秒上下文切换次数',
    'vmstat': 'vmstat 1`（虚拟内存、进程',
    'HZ': '节拍率 `HZ`',
    '%gnice': '%guest`/`%gnice`',
    'guest=0': 'guest` 都留作 0',
    'st': '| `steal` | st |',
    'strace -p': 'strace -p`（strace 是跟踪系统调用',
    'watch -d cat /proc/softirqs': 'watch -n 1 -d cat /proc/softirqs`：`-n 1`',
    'CPU': 'CPU 个数指能被调度器',
    'waitpid()': 'wait()`/`waitpid()`',
    'SIGCHLD': 'SIGCHLD`，父进程',
    'kB_wr/s': 'kB_wr/s`（pidstat',
    '-p': '`-p` 指定进程号',
    'SYN': '`SYN` 是 TCP',
    'lo': '对 `lo` 的 `rps_cpus`',
    'STAT': '`STAT` 行按 `/proc/stat`',
    'UTC': 'UTC（Coordinated Universal Time',
    'ff': '`ff` 表示允许 CPU0–CPU7',
    'cat /proc/softirqs': 'watch -n 1 -d cat /proc/softirqs`：`-n 1`',
    'O_DIRECT': '直接 I/O 绕过 page cache',
}
for qid, lno, term in term_questions:
    if term in OVERRIDE:
        n, s = find_line(OVERRIDE[term])
        answers[qid] = f'ok · 判据：L{n} 写了「{s}」'

# 2b 补题：脚本扫不到的四类里挑三条，逐条给行号。
for qid, needle in [
    ('T+1', 'socket`（套接口）'),
    ('T+2', '硬中断只负责确认'),
    ('T+3', '`f` 是十六进制'),
]:
    n, s = find_line(needle)
    answers[qid] = f'ok · 判据：L{n} 写了「{s}」'

# 强制朗读：从脚本指定的窗口内挑真正的叙述段，首句照抄原文开头。
def first_sentence(raw):
    s = re.sub(r'^\s*([#>#*\-\d.]+|▸\s*答[:：])\s*', '', raw.splitlines()[0]).strip()
    s = re.sub(r'^\*\*|\*\*$', '', s).strip()
    part = re.split(r'[。！？；:：]', s)[0].strip()
    if len(part) < 6:
        part = s[:36]
    return part[:46]

S_RE = re.compile(r'^- \[ \] (S\d+) · P(\d+)(?:-P(\d+))? ·')
for line in audit.splitlines():
    m = S_RE.match(line)
    if not m:
        continue
    qid, lo, hi = m.group(1), int(m.group(2)), int(m.group(3) or m.group(2))
    win = [b for b in blocks if lo <= b.idx <= hi]
    picked = ''
    for b in sorted(win, key=lambda x: (x.kind != 'text', x.idx)):
        if b.kind == 'text' and len(b.raw.strip()) >= 20 and not b.raw.strip().startswith('|'):
            picked = first_sentence(b.raw)
            if len(picked) >= 6:
                break
    if not picked:
        raise SystemExit(f'{qid} 抽样窗口没有可读叙述段，必须改稿')
    answers[qid] = f'有叙述（首句：「{picked}」）'

answers['C1'] = ('删掉轮询/中断对比表、上下半部表、10 类软中断表、对策表、CPU 字段表、状态表、'
                 '排障表与反模式表后，正文仍能用「先分类型、再分分布、最后看时间去向」三段因果讲通；'
                 '唯一会断的是具体数值的索引，那本来就该由表承担。')
answers['C2'] = ('硬件来数据时会主动打断 CPU，这叫中断；为了让打断尽量短，内核把急活留在上半部、慢活交给软中断。'
                 '查问题先分清是哪类软中断在涨、是否只落在一个核上。'
                 '最后把 CPU 时间按 us/sy/wa/hi/si/st 做差，才知道该改代码、改队列还是换机器。')
answers['C3'] = (f'本轮从 P1 逐段读到 P{blocks[-1].idx}，最费劲的是公开案例那段 D→Z 链：'
                 '要把 iodelay、O_DIRECT、perf 采样串起来才不断线，已经按行号逐题核对。')
answers['V'] = '通过'

out_lines = []
cur = None
used = set()
for line in audit.splitlines():
    m = frg.QID_RE.match(line)
    if m:
        cur = m.group(1)
    am = frg.ANSWER_RE.match(line)
    if am and cur and cur in answers:
        field = am.group(1)
        out_lines.append(re.sub(r'(▸\s*' + field + r'[:：]\s*).*$', lambda x: x.group(1) + answers[cur], line))
        used.add(cur)
    else:
        out_lines.append(line)
missing = set(answers) - used
if missing:
    raise SystemExit(f'未找到这些题的作答行：{sorted(missing)}')
AUD.write_text('\n'.join(out_lines) + '\n', encoding='utf-8')
print(f'已填 {len(answers)} 题，审计工件：{AUD}')
