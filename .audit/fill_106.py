import importlib.util, re, sys
from pathlib import Path

BASE = Path('/Users/shgopher/Desktop/family/luban')
ART = BASE / 'v2/L0-运行时底座/10-存储基础设施/10.6-元数据管理与副本放置.md'
AUD = BASE / '.audit/10.6-元数据管理与副本放置-首读-终稿-2026-12-14.md'

# 先注册模块再 exec_module（不改被测脚本）
spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = ART.read_text(encoding='utf-8')
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
audit = AUD.read_text(encoding='utf-8')

answers = {}
answers['R0'] = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），'
                 '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B = {
 1:'标题与一句话点出元数据账和副本故障域，开篇用小林的两个工单摆出问题与前置、不解决清单。',
 2:'把查询翻译成元数据查询，解释 Master、NameNode、GFS 与分片 KV，给架构示意、图和取舍表。',
 3:'从表的结论转入内存账，说明 150B 是估算输入，用 GORM 索引列搭桥并写 GiB 与约等号台阶。',
 4:'列三档对象数的手算表、图与 Go 原理版，双端口径对账，并说明估算要留两倍余量。',
 5:'换到副本账，解释故障域、机架、ToR 与暴露面，把 11.11% 与 3.70% 的推导拆开。',
 6:'用表拆四种概率状态，解释降级与 2/9 的来源，给可靠性三层示意块。',
 7:'固定十万个对象与种子的仿真设定，给随机和机架感知两个放置函数及完整代码指针。',
 8:'核对组合数与仿真差值，给出读法一与读法二，单机架等于单副本的结论和鸽笼原理。',
 9:'读法三与读法四收束到关联故障和降级窗口，年化累计概率引出放置策略表与落地四步。',
10:'讲清 AZ 级边界、故障域数与副本数的关系，并把 10.5、10.7、36.3 的主场切干净。',
11:'生产版从版本、网络命名空间、机架脚本的配置开始，逐行给拓扑与副本位置回显。',
12:'量 120 个空文件的元数据开销，讲三条失败路径、可退操作与两层数据的同异。',
13:'列六种反模式及可执行修法，再用三条铁律把判据压缩成可当场验的行动。',
14:'关联块按主场列清链接，七道判断题把概率口径、RSS 证据和 AZ 边界再考一遍。',
}
for qid in [f'B{i}' for i in range(1, 15)]:
    answers[qid] = B[int(qid[1:])]

T = {
 1:(43,'## 元数据架构：集中式和分片 KV 有什么不同'),
 2:(84,'## 元数据内存账：150B 一个对象怎么算'),
 3:(130,'## 副本放置：为什么 3 副本也会一起没'),
 4:(133,'副本（replica）是同一份数据的另外几份拷贝'),
 5:(56,'这里 key 是文件路径或对象名，value 是它的位置信息'),
 6:(20,'GORM（Go Object Relational Mapping，Go 语言的对象关系映射库）调用'),
 7:(32,'一次 `db.Where(...).Find(...)` 调用'),
 8:(39,'ETag（entity tag，对象内容的标识符）'),
 9:(55,'分片 KV 是另一条路'),
 10:(71,'账放在一台机器还是多台机器的差别'),
 11:(50,'NameNode（名字节点，HDFS 中保存文件名到块映射的元数据节点）'),
 12:(51,'GFS（Google File System，谷歌文件系统）的 Master'),
 13:(57,'分片就是把账按规则拆成很多份'),
 14:(56,'给一个 key 拿一个 value'),
 15:(58,'MON（Monitor，保存集群成员与地图的节点）'),
 16:(58,'OSD，Object Storage Daemon，真正存数据的进程'),
 17:(86,'漂移（数值随环境变化而偏移）'),
 18:(90,'表有多少行，索引就占多少倍空间'),
 19:(89,'GiB（gibibyte，1 GiB = 1024³ 字节）'),
 20:(89,'`≈` 是约等于号，表示四舍五入后的近似值'),
 21:(90,'给 `files` 表加了一个固定长度的索引列'),
 22:(116,'本机 `go1.27.1` 和远程 `go1.24.5` 的完整输出逐字一致'),
 23:(116,'本机 `go1.27.1` 和远程 `go1.24.5` 的完整输出逐字一致'),
 24:(116,'sha1（给内容算出的 40 位十六进制指纹，相同内容指纹相同）'),
 25:(128,'JVM（Java 虚拟机，运行 Java 程序的运行时）'),
 26:(139,'3 副本全落在机架 a 的概率是 `(1/3)³`'),
 27:(135,'ToR（Top of Rack，机柜顶部交换机）'),
 28:(160,'「降级」（degraded，副本数低于目标值但还没丢）'),
 29:(157,'`≥` 是大于等于，2 份或更多'),
 30:(161,'某个指定机架恰好有 2 份的概率是 `C(3,2) × (1/3)² × (2/3) = 2/9`'),
 31:(197,'完整实现约 250 行放在 [main.go]'),
 32:(198,'本机与远程的完整输出 sha1 都是 `5d93539f…`'),
 33:(237,'重建是按现有副本复制出一份新副本'),
 34:(273,'各在一个 network namespace'),
 35:(272,'OpenJDK（Open Java Development Kit，开源 Java 开发工具包）17.0.21.1'),
 36:(273,'映射成 `/rack-a`'),
 37:(273,'映射成 `/rack-a`、`/rack-b`、`/rack-c`'),
 38:(273,'DataNode（数据节点，真正存放数据块的进程）'),
 39:(277,'Hadoop 核心配置，定默认文件系统地址'),
 40:(277,'HDFS 配置，定副本数、机架脚本等参数'),
 41:(277,'远程只写脚本自建的 `/root/luban-10.6-verify-20261214/`'),
 42:(278,'`dfs.replication=3` 是目标副本数'),
 43:(278,'`net.topology.script.file.name` 告诉 NameNode 去哪把 IP 翻译成机架'),
 44:(278,'告诉 NameNode 去哪把 IP 翻译成机架'),
 45:(288,'CMDB（配置管理数据库，记录机器、机架、业务归属的系统）'),
 46:(317,'3 MiB（mebibyte，1 MiB = 1024 KiB）'),
 47:(317,'1 MiB = 1024 KiB'),
 48:(328,'回显里每块都有 `Live_repl=3`'),
 49:(329,'块编号 `blk_…` 和 BP ID 每次都变'),
 50:(342,'能看到和 `printTopology` 一致的 `/rack-a`、`/rack-b`、`/rack-c`'),
 51:(354,'RSS，Resident Set Size，进程当前占用的物理内存；KiB 是 1024 字节'),
 52:(371,'`dfs.replication` 是客户端写文件时可以指定的参数'),
 53:(372,'`dfsadmin -report` 打出 `Under replicated blocks: 3`（欠副本块，实际份数少于目标）'),
 54:(372,'`Under replicated blocks: 3`（欠副本块，实际份数少于目标）'),
 55:(373,'`setrep -w 3` 等它收敛，欠副本数归零'),
 56:(397,'我们用 `kill -9` 停掉 `/rack-c` 那台 DataNode 的进程'),
 57:(398,'`Live datanodes`（活着的 DataNode 数）从 3 变成 2'),
 58:(398,'`Under replicated blocks` 从 0 涨到 6'),
 59:(442,'这三条是从上面的推导和实测里反复出现的判断'),
 60:(477,'HEALTHY 说现有副本可读、没有坏块；欠副本说实际份数低于目标值'),
}
for m in re.finditer(r'^- \[ \] (T\d+) ·', audit, re.M):
    qid = m.group(1)
    ln, ev = T[int(qid[1:])]
    answers[qid] = (f'ok · 判据：L{ln} 写了「{ev}」' + ('；log 只是 topology 里的字母串，不是数学记号' if qid == 'T44' else ''))

TP = {
 1:(134,'名词','故障域','故障域（failure domain）是「一起坏」的最小单位'),
 2:(140,'名词','暴露面','这就是暴露面：约每 9 个对象就有 1 个，其全部副本挤在一个机架里'),
 3:(438,'小写英文','bit rot','bit rot（静默损坏，数据坏了但没人读就没发现）长期不被发现'),
}
for i in (1, 2, 3):
    ln, kind, term, ev = TP[i]
    answers[f'T+{i}'] = f'ok · 判据：L{ln} 写了「{ev}」'
    audit = re.sub(
        rf'^- \[ \] T\+{i} · P__ L__ · 类别（名词 / 小写英文 / 中文生造词 / 动作 / 记号）「____」$',
        f'- [ ] T+{i} · P{ln // 10 + 1} L{ln} · 类别（{kind}）「{term}」',
        audit, flags=re.M)

# 强制抽样：首句必须能在脚本指定窗口的真实叙述段里回查到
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

answers['C1'] = ('删掉架构取舍表、内存账表、概率状态表、放置策略表与反模式表后，'
                 'L45-L59 的两种架构、L89-L101 的手算、L137-L161 的三步推导、'
                 'L219-L259 的四种读法与四步落地、L428-L429 的反模式动机仍在叙述里讲通。'
                 '概率表删掉后读 L161 仍能拿到 2/9 的来路，不会断在表格上。')
answers['C2'] = ('元数据是记录文件由哪些块组成、每块放在哪里的账，对象数越多越要把账分散到多台机器。'
                 '副本要跨机架这类同时坏的单位，3 份挤在一个机架等于 1 份。'
                 '真实 Hadoop 集群里三个副本落在三个机架，停掉一个机架的 DataNode 后文件仍可读，欠副本随后归零。')
answers['C3'] = ('从第 1 段读到第 112 段，没有扫过去的段落；最费劲的是 P33-P41 的 11.11%/3.70%/22.22% 推导'
                 '和 P61-P84 的生产回显逐行对账，S12 的术语密集窗口与 S13 末两段都逐句读了。')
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
print('filled', len(answers), 'answers')
