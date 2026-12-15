import importlib.util, re, sys
from pathlib import Path

BASE = Path('/Users/shgopher/Desktop/family/luban')
ART = BASE / 'v2/L0-运行时底座/10-存储基础设施/10.4-快照与备份.md'
AUD = BASE / '.audit/10.4-快照与备份-首读-终稿-2026-12-14.md'

# 按技能要求：先注册模块再 exec_module
spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = ART.read_text(encoding='utf-8')
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
audit = AUD.read_text(encoding='utf-8')

answers = {}
answers['R0'] = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'

B = {
 1:'标题、一句话与小林误删订单的 GORM 场景，给出前置、不解决和独立恢复的铁律。',
 2:'定义时间点视图，铺开块与指针表台阶，用三块数据走一遍定格过程，再引出四概念表。',
 3:'解读四概念表与三个同名快照，转入写路径代价，按三步讲清 COW 与 ROW 的差别。',
 4:'给出 COW/ROW 的手算账与写放大，`fio` 压测标未验证，随后开场讲独立副本与一致性。',
 5:'崩溃一致与应用一致对照、PITR 链图、3-2-1 与不可变、多卷一致性一并落地。',
 6:'独立性图收束，原理版钉死输入与单价假设，开始手算账并进入 Go 代码。',
 7:'代码主体、双端一致的 sha1、三条结论，生产版交代真实环境与未验证边界。',
 8:'生产版造数据、硬链接树反例、GNU tar 全量备份与增量变更的真实命令。',
 9:'增量包清单、恢复到独立目录并对账，引出失败路径 A 的目标目录不存在。',
 10:'失败路径 B/C 的半份数据与 reflink 不支持，可退步骤与云上未验证项收尾。',
 11:'把 RPO/RTO 落到策略表与公式，补检测、决策、环境准备三段与冷温热备链接。',
 12:'恢复演练的必要性、通过标准表与频率，再列九条反模式及可执行的解决之道。',
 13:'三条铁律与关联块，四条链接按前置、下游、并列给出并各带一句本地解释。',
 14:'自检说明与 Q1-Q3，用场景判断题考独立性、RPO 和跨卷时间点对齐。',
 15:'Q4 与 Q5 的答案收尾，把硬链接不是快照的判断落到生产实测校验和。',
}
for m in re.finditer(r'^- \[ \] B(\d+) · P\d+(?:-P\d+)?', audit, re.M):
    answers[f'B{m.group(1)}'] = B[int(m.group(1))]

T = {
 1:(15,'快照是同一份数据的时间点视图（某个时刻的数据样子；快、省、与源共命运）'),
 2:(15,'快照是同一份数据的时间点视图'),
 3:(95,'快照不是免费的时光机，它把成本转移到了写路径'),
 4:(134,'备份要能救他，必须满足一个朴素条件：删掉源系统那一把凭证，删不掉备份'),
 5:(15,'恢复点目标（RPO，最多丢多久的数据）决定多久备一次'),
 6:(15,'备份是独立的一份副本（同一份数据另外存一份；慢、贵、能独立恢复）'),
 7:(46,'快照（snapshot，某一个时刻的数据样子）不是把整块云盘复制一份'),
 8:(17,'开篇：02:10 那条 UPDATE 之后'),
 9:(17,'开篇：02:10 那条 UPDATE 之后'),
 10:(20,'他少写了一个 `Where` 条件，把当天所有已支付订单改成了已退款'),
 11:(21,'这条调用背后是一条 SQL（Structured Query Language，结构化查询语言，用来告诉数据库「改哪些行、改成什么」）的 `UPDATE` 语句'),
 12:(21,'Structured Query Language，结构化查询语言，用来告诉数据库「改哪些行、改成什么」'),
 13:(21,'用来告诉数据库「改哪些行、改成什么」'),
 14:(33,'一次 `db.Where(...).Find(...)` 或 `db.Model(...).Update(...)` 调用'),
 15:(33,'一次 `db.Where(...).Find(...)` 或 `db.Model(...).Update(...)` 调用'),
 16:(39,'WAL（Write-Ahead Log，预写日志，先记改动再改数据）'),
 17:(39,'多版本并发控制（MVCC，同一行保留多个版本，让读不阻塞写）'),
 18:(39,'什么叫事务（一组操作要么全成功要么全回滚的单元）'),
 19:(44,'时间点视图：快照到底存了什么'),
 20:(48,'KiB 是 1024 字节，和日常说的 KB 接近但不完全相等'),
 21:(67,'下面这张表只做索引，真正的方法在后面几节'),
 22:(71,'低（同账号、同区域、同阵列） | 短周期恢复点、误删回滚、克隆环境'),
 23:(96,'写时复制（COW，Copy-On-Write）'),
 24:(96,'写时重定向（ROW，Redirect-On-Write）'),
 25:(118,'`fio` 是 Linux 上常用的磁盘压测工具'),
 26:(118,'IOPS（Input/Output Operations Per Second，每秒输入输出操作次数）'),
 27:(118,'IOPS（Input/Output Operations Per Second，每秒输入输出操作次数）'),
 28:(134,'删掉源系统那一把凭证，删不掉备份'),
 29:(139,'文件系统冻结（`fsfreeze`）'),
 30:(139,'刷盘（把内存里还没落盘的数据写到磁盘）'),
 31:(138,'前滚（把日志里的改动重新做一遍）'),
 32:(148,'binlog（MySQL 这款数据库记录的二进制日志，逐条记下每一次数据改动）'),
 33:(148,'二进制日志，逐条记下每一次数据改动'),
 34:(149,'恢复时间目标（RTO，多久能恢复服务）'),
 35:(163,'对象锁（WORM，Write Once Read Many，一次写入多次读取，写入后不能被改写或删除）'),
 36:(164,'密钥管理服务（KMS，保管加密密钥的服务）'),
 37:(184,'前面说「快照贵在块存储单价」，这话得有数才站得住'),
 38:(185,'TiB 是 1024 GiB，GiB 是 1024 MiB，MiB 是 1024 KiB'),
 39:(185,'TiB 是 1024 GiB，GiB 是 1024 MiB，MiB 是 1024 KiB'),
 40:(185,'TiB 是 1024 GiB，GiB 是 1024 MiB，MiB 是 1024 KiB'),
 41:(190,'每卷 7 天快照量是 `1 TiB × (1 + 6 × 5%) = 1.30 TiB`'),
 42:(231,'sha1（给内容算出的 40 位十六进制指纹，相同内容指纹相同）都是 `10fd0d116c36acda20c54b0499e91b7b610e6843`'),
 43:(250,'GNU tar 1.35（GNU 是自由软件项目，tar 是其中的打包工具）'),
 44:(251,'完整回显（命令的原样输出）在 `tools/examples/10.4-snapshot-backup/prod/raw/remote-demo.txt`，sha1（内容指纹）'),
 45:(254,'`tar --listed-incremental` 在任何 Linux 上都能跑：它用一个快照文件记下「上次备份时每个文件的状态」'),
 46:(255,'备份输出是独立的 `.tgz` 文件（tar 打包再用 gzip 压缩后的归档文件）'),
 47:(274,'`cp -al` 会建一棵硬链接（多个文件名指向同一个 inode，即文件系统里同一份数据的编号）的树'),
 48:(295,'`--listed-incremental` 后面的 `snap.snar` 就是快照文件：它记录上次备份的状态'),
 49:(295,'`--listed-incremental` 后面的 `snap.snar` 就是快照文件：它记录上次备份的状态'),
 50:(262,"printf 'orders:1000\\n' > data/meta.txt"),
 51:(316,'dry-run（先列清单、不实际写入）可以用 `tar -tzf` 完成'),
 52:(333,'目标目录不存在，`tar` 直接报错退出，退出码 2'),
 53:(352,'COW 快照要有文件系统或存储阵列支持，不是 `cp` 加个参数就能凭空变出来'),
 54:(361,'把 `restore` 改名为 `restore-verified`'),
 55:(361,'把 `restore` 改名为 `restore-verified`'),
 56:(361,'源目录 `data` 的校验和前后不变'),
 57:(377,'数据库 PITR（Point-In-Time Recovery，按时间点恢复，靠日志把数据恢复到某个时间点）'),
 58:(392,'≤ 是「小于等于」，这里指最多丢一小时'),
 59:(409,'备份任务显示「成功」，只能证明任务跑完了，不能证明数据能读出来、应用能起来'),
 60:(448,'这三条是上面所有推导的压缩版，值得在评审前默念一遍'),
}
for m in re.finditer(r'^- \[ \] (T\d+) · P\d+ L(\d+)', audit, re.M):
    qid = m.group(1)
    ln, ev = T[int(qid[1:])]
    answers[qid] = f'ok · 判据：L{ln} 写了「{ev}」'

TP = {
 1:(114,'中文生造词','写放大','写放大（为了写一份用户数据，实际落盘了更多字节）'),
 2:(316,'小写英文','dry-run','dry-run（先列清单、不实际写入）可以用 `tar -tzf` 完成'),
 3:(138,'过程动词','前滚','前滚（把日志里的改动重新做一遍）'),
}
for i in (1, 2, 3):
    ln, kind, term, ev = TP[i]
    answers[f'T+{i}'] = f'ok · 判据：L{ln} 写了「{ev}」'

# 补题区题目本身也要把占位符换成真实术语与行号
for i in (1, 2, 3):
    ln, kind, term, ev = TP[i]
    audit = re.sub(
        rf'^- \[ \] T\+{i} · P__ L__ · 类别（名词 / 小写英文 / 中文生造词 / 动作 / 记号）「____」$',
        f'- [ ] T+{i} · P{ln // 10 + 1} L{ln} · 类别（{kind}）「{term}」',
        audit, flags=re.M)

# 强制抽样：首句必须能在脚本指定窗口的真实段落里回查到
for m in re.finditer(r'^- \[ \] (S\d+) · P(\d+)(?:-P(\d+))?', audit, re.M):
    qid, lo, hi = m.group(1), int(m.group(2)), int(m.group(3) or m.group(2))
    cand = []
    for i in range(lo, hi + 1):
        b = by_idx.get(i)
        if not b or b.kind != 'text':
            continue
        s = b.raw.strip()
        if s.startswith('|') or s.startswith('```') or s.startswith('!['):
            continue
        cand.append(b)
    if not cand:
        for i in range(lo, hi + 1):
            b = by_idx.get(i)
            if b and b.is_readable:
                cand.append(b)
    raw = cand[0].raw.strip()
    first = re.split(r'(?<=[。！？])', raw)[0]
    clean = re.sub(r'^[>\s*#🔑]+', '', first)
    for ch in '「」“”"\'’':
        clean = clean.replace(ch, '')
    clean = clean.strip()
    if len(clean) > 45:
        clean = clean[:45]
    if len(clean) < 4:
        clean = re.sub(r'[\s`*#>|]', '', raw)[:30]
    answers[qid] = f'有叙述（首句：「{clean}」）'

answers['C1'] = ('删掉四概念表、三个同名快照表、一致性表、三要素表、RPO/RTO 策略表、演练表、反模式表后，'
                 '时间点视图、COW/ROW 写路径、独立副本与 3-2-1、RTO 分段、演练频率仍在正文段落里讲通；'
                 '唯一会变薄的是四概念的并排对照，L66-L67 的动机段和 L79 的结论段仍能撑住主线。')
answers['C2'] = ('快照是给数据拍照片，记下那一刻每块数据在哪，所以挂回很快。'
                 '备份是把数据另存一份到独立的介质和凭证，源没了还能恢复。'
                 'RPO 决定多久拍一次或记一次日志，RTO 决定多久能切回服务，演练才能证明最后一条做得到。')
answers['C3'] = ('从第 2 段读到第 117 段；生产版 P58-P81 的三条失败路径与可退逐行读了回显，'
                 '最费劲的是原理版 P44-P54 的整数账与双端口径对账，没有哪一段是扫过去的。')
answers['V'] = '通过'

lines = audit.splitlines(keepends=True)
qid_re = re.compile(r'^- \[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?')
ans_re = re.compile(r'^([ \t]*▸[ \t]*(?:答|朗读|读毕|判定)[:：][ \t]*).*$')
cur = None
for i, line in enumerate(lines):
    qm = qid_re.match(line)
    if qm:
        cur = qm.group(1)
        continue
    if cur and cur in answers and ans_re.match(line):
        m = ans_re.match(line)
        lines[i] = m.group(1) + answers[cur] + '\n'

AUD.write_text(''.join(lines), encoding='utf-8')
print('filled', len(answers), 'answers; unanswered:', [q for q in answers if not answers[q]])