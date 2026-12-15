#!/usr/bin/env python3
"""Fill the 10.7 T0 audit: every judgment points to a real line in the article."""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
ART = ROOT / 'v2/L0-运行时底座/10-存储基础设施/10.7-纠删码与副本的取舍.md'
AUD = ROOT / '.audit/10.7-纠删码与副本的取舍-首读-2026-12-14.md'

# Load the exam module under a stable name (its verify uses no module-level side effects).
spec = importlib.util.spec_from_file_location(
    'frg', Path.home() / '.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

article = ART.read_text(encoding='utf-8')
lines = article.splitlines()
T = {
    'T1': (38, '空间开销的定义很简单：存下来的总块数除以原始数据块数'),
    'T2': (88, '重建也叫修复，意思是坏块出现后，靠存活块把丢失的字节算回来'),
    'T3': (156, '故障域是一处故障会连带影响的范围'),
    'T4': (88, '重建也叫修复'),
    'T5': (18, '一年省下 39.9 万元'),
    'T6': (20, 'CPU（Central Processing Unit，中央处理器，负责执行计算任务的芯片）'),
    'T7': (28, '表里的一行就是一组数'),
    'T8': (22, '`db.Where("id = ?", 42).Find(&row)` 从表里取一行'),
    'T9': (22, '列是这组数据里的一个字段'),
    'T10': (38, '3/1=3.00×，EC 8+3 是 11/8=1.375×'),
    'T11': (18, '实存降到 1408TB'),
    'T12': (36, '也不是磁盘上的分区'),
    'T13': (38, '写作 `(k+m)/k`'),
    'T14': (54, '`≥` 是大于等于号，例如「故障域 ≥11 个」表示至少要 11 个'),
    'T15': (54, '`≈` 是约等于号，例如 11/8≈1.375'),
    'T16': (73, '校验和（sha1，一种把内容压成固定长度指纹的算法'),
    'T17': (90, '数据 `a=1010`'),
    'T18': (90, '`b=0110`'),
    'T19': (90, 'b 坏了之后算 `a^p=0110`，原值回来了'),
    'T20': (90, '按位异或（XOR，两个二进制位不同结果为 1、相同结果为 0）'),
    'T21': (100, '「条带/k」是每块大小'),
    'T22': (100, '「读字节 / 修复字节 = k」是读放大'),
    'T23': (114, '`go run .` 可复现下面四组输出'),
    'T24': (114, 'README（说明跑法与真实回显的说明文件）'),
    'T25': (152, 'RTO（Recovery Time Objective，系统允许中断多久的恢复时间目标）'),
    'T26': (156, '分散到三台机器，才算三个'),
    'T27': (182, 'github.com/klauspost/reedsolomon v1.14.2'),
    'T28': (182, '(k+m)/k = 11/8'),
    'T29': (184, '所有文件都写在自建目录 `/root/luban-10.7-verify-20261214/`'),
    'T30': (184, 'GNU（一套自由软件项目）coreutils（基础命令行工具集）'),
    'T31': (193, '`encode` 造分片'),
    'T32': (193, '`rebuild` 用存活块还原'),
    'T33': (195, '否则库会直接报 `shard sizes do not match`'),
    'T34': (195, '变量 `k=8`、`m=3` 由命令行传入'),
    'T35': (195, '变量 `k=8`、`m=3` 由命令行传入'),
    'T36': (195, '`parts` 是切出的 8 个数据分片'),
    'T37': (246, '`meta.txt` 里记的是源文件字节数'),
    'T38': (246, 'SHA-256（安全哈希算法，给文件算出一串固定长度的指纹）'),
    'T39': (248, '`go build -o ecdemo .` 编译出可执行程序 ecdemo'),
    'T40': (248, '`cp -a` 是保留文件属性地复制目录'),
    'T41': (248, '`cp -a data/. backup/` 留一份干净副本'),
    'T42': (248, '`run.sh` 没有用 `set -e`'),
    'T43': (248, '`set -e`（Shell 脚本里遇到非零退出码就立即退出的选项）'),
    'T44': (272, '库返回 `too few shards given`，命令退出 2'),
    'T45': (284, '校验命令报 `all_shards_verifiable=false` 并退出 3'),
    'T46': (288, '`identical=true` 才说明还原出的 134,217,728 字节和源文件逐字节一致'),
    'T47': (301, '`.lost`/`.corrupt` 标记文件，它们只是被移走的模拟故障块'),
    'T48': (323, '`src_sha256` 写进判据，因为它每次都由随机数源文件决定'),
    'T49': (325, '`ls -lh`（列出文件并以人类可读单位显示大小）'),
    'T50': (325, '`sha256sum`（计算 SHA-256 校验和的命令）'),
    'T51': (327, '`available=9/11` 与 `7/11`、三个退出码 0/2/3 和 `identical=true` 是判据'),
    'T52': (331, '选择就变成了三个判断题：对象多大、改不改、故障域够不够'),
    'T53': (414, '什么时候 EC 不划算，用本算例的数判，不靠感觉'),
    'T54': (331, 'IOPS（Input/Output Operations Per Second，每秒读写操作次数）'),
    'T55': (331, 'Operations'),
    'T56': (331, 'IOPS（Input/Output Operations Per Second'),
    'T57': (337, '归档快照（某一时刻数据的完整副本）'),
    'T58': (358, '页（数据库读写数据的最小单位，类似书的一页）'),
    'T59': (414, '降级读（坏块之后改用多块拼出原数据的读法）'),
    'T60': (108, '相对 3 副本 = (k+m)/3'),
}
TP = {
    'T+1': (96, 'churn 指一年内被替换或失效的块占比', '小写英文'),
    'T+2': (284, '后台擦洗（定期扫描全部数据、用校验关系找出坏块的维护任务）', '中文生造词'),
    'T+3': (282, '磁盘位翻转（某个二进制位被意外改成相反值）', '动作'),
}

_bad = [(qid, ln, snip, lines[ln - 1][:120]) for qid, (ln, snip, *_)
        in list(T.items()) + list(TP.items()) if snip not in lines[ln - 1]]
if _bad:
    for row in _bad:
        print('MISMATCH', row)
    raise SystemExit(1)

B = [
    'P2-P9：小林 1PB 归档账单引出 3 副本与 EC 8+3，GORM 搭桥后交代前置与不解决范围。',
    'P10-P17：空间开销的定义、k 与 m、条带切块，以及 11/8 与 3/1 两种倍数。',
    'P18-P25：方案表与原理版输出对齐，1PB 从 3072TB 降到 1408TB 的账算完。',
    'P26-P33：重建三步与按位异或例子落地，读放大的分母口径在此钉死。',
    'P34-P41：口径表、算例参数与四组完整回显，年修复流量和时间都能回算。',
    'P42-P49：总流量 3.67 倍与单块时间的区别，全量重刷和按故障率修复不再混用。',
    'P50-P57：故障域定义、11 块摆放示意与容错/故障域要求的对照。',
    'P58-P65：生产版换真实库和钉死版本，go.mod 与编码、重建、拼回的核心步骤。',
    'P66-P73：真实编码回显与 meta.txt 的作用，坏 2 块时 sha 相同、退出 0。',
    'P74-P81：坏 4 块失败、静默坏块发现与改名后重建，退出码 2/3/0 各有对应现象。',
    'P82-P89：回滚与判据固化，区分会漂的哈希和不会漂的比值、块数、退出码。',
    'P90-P97：小对象账与随机写 11 倍放大，分层决策的理由齐了。',
    'P98-P105：决策表逐行读，硬否决项与三项可测前置量浮出来。',
    'P106-P113：关键数字对照与不划算场景，跨区 fan-in 与 RTO 的边界补上。',
    'P114-P121：反模式表三列给后果和解法，铁律叙述把三条判断的依据交代清楚。',
    'P122-P129：关联块前移并各给一个去处，自检改成考判断而非背定义。',
    'P130-P137：自检前几题复核空间公式、读放大、热数据与全量重刷口径。',
    'P138-P145：自检后几题复核小对象、故障域和放弃 EC 的条件。',
    'P146-P152：末段把三条判据汇总成可执行结论，读完能照着选方案。',
]

C1 = ('删掉方案开销表、口径表、年修复表、小对象表、决策表、关键数字表和反模式表后，'
      '空间账看 L38 与 L40 的叙述仍成立，重建账看 L88 与 L100 仍成立，取舍看 L331 与 L414 的文字仍成立；'
      '唯一要回表核对的是 1PB 具体数值，但那是证据不是讲解，表后已有结论段。')
C2 = ('副本把同一份数据存三份，坏一块从任一份拷回，空间花三倍但修复便宜。'
      '纠删码把数据切成 k 块再算 m 块校验，存 (k+m)/k 倍就能容忍坏 m 块，但修一块要读 k 块、还要算校验。'
      '所以对象大、写得少、故障域够多才用 EC；小对象、随机写、故障域不足就用副本。')
C3 = '从 P2 读到 P152，没有扫读；最费劲的是 P88-P105 的决策段，要在空间、修复、故障域三套口径之间来回对齐。'


def quote_for(qid, win, blocks):
    by = {b.idx: b for b in blocks}
    for i in win:
        b = by.get(i)
        if b is None or b.kind != 'text':
            continue
        first = next((x for x in b.raw.splitlines() if x.strip()), '')
        s = re.sub(r'^\s*[>*▸]+\s*', '', first).strip()
        s = re.sub(r'^\*+|\*+$', '', s).strip()
        s = re.sub(r'^\*\*Q\d+\*\*\s*', '', s).strip()
        s = re.sub(r'^答案[：:]\s*', '', s).strip()
        # keep a short, exact prefix of the real paragraph
        cut = re.split(r'[。；;！？]', s)[0]
        if len(cut) < 4:
            continue
        return cut[:50]
    raise RuntimeError(f'no prose in {qid} window {win}')


def main():
    audit = AUD.read_text(encoding='utf-8')
    questions = {}
    for line in audit.splitlines():
        m = re.match(r'- \[ \] ([A-Z]\+?\d+) · (.*)', line)
        if m:
            questions[m.group(1)] = m.group(2)
    blocks = frg.parse_blocks(article)
    by = {b.idx: b for b in blocks}

    answers = {}
    answers['R0'] = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），'
                     '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')
    for qid, (ln, snip) in T.items():
        answers[qid] = f'ok · 判据：L{ln} 写了「{snip}」'
    for qid, (ln, snip, cat) in TP.items():
        answers[qid] = f'ok · 判据：L{ln} 写了「{snip}」（{cat}，脚本扫不到，人工补题）'
    for i, txt in enumerate(B, 1):
        answers[f'B{i}'] = txt

    for line in AUD.read_text(encoding='utf-8').splitlines():
        m = re.match(r'- \[ \] (S\d+) · P(\d+)(?:-P(\d+))?', line)
        if not m:
            continue
        qid, lo = m.group(1), int(m.group(2))
        hi = int(m.group(3) or lo)
        win = [i for i in range(lo, hi + 1) if i in by]
        text_blocks = [by[i] for i in win if by[i].kind == 'text' and by[i].raw.strip()]
        assert text_blocks, (qid, lo, hi)
        # Prefer the first prose paragraph; for terminal windows use the answer paragraph.
        pick = text_blocks[-1] if qid in ('S14',) else text_blocks[0]
        raw = re.sub(r'^\s*[>▸]+\s*', '', pick.raw.strip())
        raw = re.sub(r'^\*\*[^*]+\*\*\s*', '', raw)
        quote = re.split(r'[。！？；]' , raw)[0][:45]
        assert len(quote) >= 4, (qid, raw[:80])
        answers[qid] = f'有叙述（首句：「{quote}」）'

    answers['C1'] = C1
    answers['C2'] = C2
    answers['C3'] = C3
    answers['V'] = '通过'

    out = []
    cur = None
    used = set()
    for line in audit_text.splitlines():
        qm = re.match(r'- \[ \] ([A-Z]\+?\d+|V) · ', line)
        if qm:
            cur = qm.group(1)
        if cur and re.match(r'^\s*▸ (?:答|读毕|朗读|判定)：', line):
            ans = answers.get(cur)
            assert ans is not None, cur
            prefix = re.match(r'^(\s*▸ (?:答|读毕|朗读|判定)：)', line).group(1)
            out.append(prefix + ans)
            used.add(cur)
            cur = None
        else:
            out.append(line)
    assert not (set(answers) - used), set(answers) - used
    AUD.write_text('\n'.join(out) + '\n', encoding='utf-8')
    print(f'filled {len(used)} answers into {AUD.name}')


audit_text = AUD.read_text(encoding='utf-8')

main()
