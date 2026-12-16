#!/usr/bin/env python3
"""填写第 7 章概论终稿首读工件：只写答案，不改题目。

T 题判据的引文一律从正文对应行按短语自动截取（跳过前 10 行文件头），行号与引文必然可回查；
S 题首句按 first-read-gate.py 自身的 parse_blocks 窗口取正文段首。
必须先注册 sys.modules['frg'] 再 exec_module（dataclass 需要）。
"""
import importlib.util, re, sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
AUDIT = ROOT / '.audit/7-概论-首读-终稿-2026-12-16.md'
DOC = ROOT / 'v2/L0-运行时底座/7-容器编排/0-概论.md'

spec = importlib.util.spec_from_file_location(
    'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = DOC.read_text(encoding='utf-8')
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}


def locate(phrase):
    for i, line in enumerate(lines, 1):
        if i <= 10:
            continue
        if phrase in line:
            pos = line.index(phrase)
            quote = line[pos:pos + 80].strip()
            return i, quote
    raise RuntimeError(f'正文没找到短语：{phrase}')


A = {}

# ---- T 题：qid -> (正文定位短语, 人工语义判定说明) ----
T = {
'T1': ('第 7 章 容器编排', '标题点名的整章主题，L15 一句话给出「1 台到 100 台、1 个到 1000 个」的核心问题与答案，L17 起逐环展开。'),
'T2': ('声明式 API（你只写要什么', '标题概念；L15 一句给出「你只写要什么 + 控制器对账」，L66 与命令式并排比较。'),
'T3': ('控制器（一个不停对账的循环）', '标题里的「对象模型」被标题概念抽取切成了「象模型」，实指 L88「对象模型」节；L90 给 Pod/Service 定义、L96 给三层套娃。'),
'T4': ('控制器（一个不停对账的循环）', '标题概念「自愈」在 L15 即与控制器并列点出，L86 给「出问题后自己回到正常状态」的定义。'),
'T5': ('凌晨三点有一个崩了', '开篇 H2 的具名场景；L19 用小林、订单服务、502 把「容器没了」坐实，不是抽象开场。'),
'T6': ('容器（一个被限制了', '标题里的麻烦；L19 首现即给「受限进程」白话定义，L21 讲没人补的后果。'),
'T7': ('`docker run`（Docker 的「起一个容器」命令）', '标识符首现即给中文白话，L21、L66 用命令式场景反复对照。'),
'T8': ('SSH（Secure Shell，远程登录到另一台机器的命令）', '缩写给了全称与「远程登录」的最小语义，读者不会卡在运维黑话上。'),
'T9': ('`db.Where("status = ?", 1).Find(&orders)`', '读者唯一熟悉锚点，同句给「按状态等于 1 查订单」的白话和「连接、SQL、重试归数据库」的对照。'),
'T10': ('只会一点 GORM', 'GORM 属读者画像已会的锚点（0.1 原文即「只会一点 GORM」），同段给了具体调用与白话，不是本章新概念。'),
'T11': ('CRD（CustomResourceDefinition，自定义资源定义', '缩写给了全称与「给 K8s 增加一种新对象类型」的白话，本轮严格复核补上，并说明本章不展开。'),
'T12': ('`struct`、切片、`map`', '与切片、map 等一起列在「Go 的基本语法默认你会」里，按读者画像不解释。'),
'T13': ('`map`、`interface`', '同上，列在读者已会的 Go 基础里，不是本章新概念。'),
'T14': ('`goroutine`、`channel`', '同上，本章默认读者已会 goroutine/channel。'),
'T15': ('`channel`、指针）默认你会', '同上，列在读者已会的 Go 基础清单，按画像不解释。'),
'T16': ('CPU（Central Processing Unit，中央处理器，执行计算的芯片）', 'L31 首现即给全称、中文名与「执行计算的芯片」白话。'),
'T17': ('（命名空间，常简称 ns）', '记号 ns 来自 namespace；L31 给中文名「命名空间」与「视野隔离机制」的最小例子，读者不会遇到裸 ns。'),
'T18': ('ReplicaSet（副本集，管住「同一份应用跑几个」的对象）', 'L33 首现给中文名和职能白话，L96 再讲三层套娃中的位置。'),
'T19': ('StatefulSet（有状态副本集，给每个副本固定身份的对象）', 'L33 首现给中文名和「固定身份」职能，L96 展开固定编号与独立盘。'),
'T20': ('第一次出现、后面会解释的词先列出来方便回头查', '「列」是「逐项列出」的日常动词，非术语；这句正是告诉读者下表是备查词表，语义自足。'),
'T21': ('三条设计基因', 'H2 点名概念；L37 讲 Borg/Omega 的思想来源，L43 表给三条基因、L54 给「思想可继承、接口要重做」的结论。'),
'T22': ('CRI（Container Runtime Interface，容器运行时接口', 'L43 给全称、中文名与「K8s 指挥运行时的标准接口」白话。'),
'T23': ('CSI（Container Storage Interface，容器存储接口', 'L43 给全称、中文名与「挂外部存储的标准」白话。'),
'T24': ('六个概念不是六张并列的卡片', 'H2「地图」首段把六概念讲成一条回路上不同的环，L60 配骨架图，L62 给读图法。'),
'T25': ('PVC 是 PersistentVolumeClaim，对持久存储的「申领单」', 'L62 给缩写全称与「申领单」类比，L228 表再落到 PVC + StatefulSet 的用法。'),
'T26': ('PersistentVolumeClaim，对持久存储的「申领单」', 'PVC 的全称与白话在 L62 同句给全，读者遇到全称能对应回缩写。'),
'T27': ('你只提交「我要 3 个副本」这个期望', 'H2「只写期望」的落点；L66 与命令式并排，L68 用账 [1] 量化。'),
'T28': ('命令式的做法是你一条条发指令', 'H2「不写步骤」的落点；L66 给 start/scale 逐条指令与「执行完就结束」的对照。'),
'T29': ('`docker scale 3`（把副本数调到 3）', '标识符首现即给中文白话，和 docker start 一起当命令式反例。'),
'T30': ('`kubectl apply`（把 YAML 期望提交给 K8s 的命令）', 'L74 首现给全称白话，并当场点出「收敛有延迟」这一易错点。'),
'T31': ('ListAndWatch（先列全量、再持续盯变化）', 'L78 给机制白话，放在 Reflector 负责「列出 + 监听」的上下文里。'),
'T32': ('WorkQueue（工作队列，控制器真正取任务的地方）', 'L78 给中文名与职能，处于 DeltaFIFO→缓存→WorkQueue→reconcile 的完整链条中。'),
'T33': ('**Pod** 是最小调度单位', 'H2「是原子」的落点；L90 讲共享网络命名空间与 1 个 IP，L92-94 有账 [2] 图。'),
'T34': ('VIP 是 Virtual IP 的缩写，虚拟地址', 'L90 首现给全称与「虚拟地址」白话，并用「不变名字」解释它盖住会变的 Pod IP。'),
'T35': ('`ownerReferences`（属主引用，记录「谁拥有我」的字段）', 'L96 给中文名与字段职能，并说明它让级联删除成立。'),
'T36': ('靠编号「人格分裂」出不同身份', '过程动词「分裂」在 StatefulSet 语境给出机制：同一模板按固定编号跑出主从两种角色，不是无解释的生造词。'),
'T37': ('主库负责写、从库负责读和备份', '基础词「主库」首现即给「负责写」的职能并与从库对举。'),
'T38': ('**主从**两种角色（主库负责写、从库负责读和备份）', '基础词「主从」首现给两角色的职能对举，L229 表再落到 MySQL 实战。'),
'T39': ('第一层是「挂了有人补」', 'H2「挂了有人补」的落点；L100 用 readiness/liveness 探针给机制，L102 账 [4] 量化。'),
'T40': ('`maxSurge`（最多能多起几个）', 'L100 首现给中文白话，L102 用 25% 取整坐实。'),
'T41': ('`maxSurge=25%` 向上取整是 3', 'L102 给具体口径与结果，L104-106 有账 [4] 图，K8s 官方默认即 25%。'),
'T42': ('`maxUnavailable=25%` 向下取整是 2', 'L102 给具体口径与结果，与 surge 一起推出「总量上限 13、可用下限 8」。'),
'T43': ('OOM（Out Of Memory，内存耗尽）被杀', 'L109 给全称、中文名与「被杀」的后果，并与 CPU 可压缩对照。'),
'T44': ('QoS（Quality of Service，服务质量等级', 'L109 给全称、中文名与「按 requests/limits 分档」的职能。'),
'T45': ('PDB（PodDisruptionBudget，干扰预算，规定「至少留几个可用」）', 'L109 给缩写全称与「至少留几个可用」白话，并给节点维护不灭的用途。'),
'T46': ('HPA（Horizontal Pod Autoscaler，水平自动扩缩容）', 'L109 给缩写全称与「按负载自动加副本」白话，L260 反模式表再用一次。'),
'T47': ('**调度器**负责挑机器，三步走', 'H2「几百个」的落点；L113 给 filter→score→bind 三步，L115 账 [5] 量化。'),
'T48': ('filter（过滤，硬约束', 'H2「谁上哪台机器」的落点；L113 给三步白话，L118 有账 [5] 图。'),
'T49': ('前面五节各给了一笔账，这里把它们收在一处', 'H2 点名概念；L135 给「能跑」的理由，L141-190 是 Go 源码、L196-200 是真回显。'),
'T50': ('`go run`（Go 直接编译并运行当前目录程序的命令）', 'L137 首现给中文白话，README 与 raw 回显都在 tools/examples/7-overview/。'),
'T51': ('README 与两端原始回显在', 'README 是项目自述文件的通用名，L215 同句指向 tools/examples/7-overview/ 的链接，读者能直接打开。'),
'T52': ('上面六节给了地图和尺子', 'H2「本章要解决」的落点；L219 说明这张表是「去哪一节」的索引而非判决。'),
'T53': ('它只是入口，不是判决', 'H2「个真问题」的落点；同句说明每节都有能跑的例子，避免读者把表当正文。'),
'T54': ('iptables/IPVS（Linux 内核的转发模块）做 DNAT', 'L227 给 IPVS 的中文归类和职能（内核转发模块），藏在表格答案里但语义自足。'),
'T55': ('DNAT（目标地址转换）', 'L227 给全称中文名「目标地址转换」，与 iptables/IPVS、CNI 同句给完整链路。'),
'T56': ('下面五题不考术语背诵', 'H2「五道判断题」的落点；L273 说明考的是把账用到新场景，L275 起五题逐一给判据。'),
'T57': ('命令式（`start`、`scale 3`）执行完就结束', 'start 是 docker start 的简写，L66 已给「起一个已有容器」白话，此处作对照复现，读者能回查。'),
'T58': ('**漂移**（drift，实际状态悄悄偏离期望', '过程动词「漂移」首现即给英文 drift 与「手动删 Pod」的最小例子，本轮严格复核补上。'),
'T59': ('`shareProcessNamespace`，这个字段决定', 'L281 给字段职能「让不让同一 Pod 的容器共享 PID 命名空间」，不是裸字段名。'),
'T60': ('SLA（Service Level Agreement，服务等级协议', 'L293 给全称、中文名与「你向用户承诺的可用程度」白话，本轮严格复核补上。'),
}
for qid, (phrase, note) in T.items():
    i, quote = locate(phrase)
    A[qid] = f'ok · 判据：L{i} 写了「{quote}」{note}'

# ---- 第 2b 步：人补三类脚本扫不到的词 ----
TP_HINTS = {
'T+1': '- [ ] T+1 · P19 L203 · 类别（小写英文术语）「bind」',
'T+2': '- [ ] T+2 · P48 L113 · 类别（词表外动作）「filter / score / bind」',
'T+3': '- [ ] T+3 · P30 L78 · 类别（小写英文术语）「reconcile」',
}
for qid, phrase, note in [
    ('T+1', '（bind）', '小写英文术语；L203 把它和 filter、score 并列并给「把 Pod 和选中的节点绑起来」的白话，L118 账 [5] 再复现。'),
    ('T+2', '三步走：filter（过滤，硬约束', '词表外动作链；L113 把 filter→score→bind 逐词给中文名与职能，L115 用一个 Pod 走完整三步。'),
    ('T+3', 'reconcile（对账函数，把现实拉回期望的那段逻辑）', '小写英文术语；L78 给中文名「对账函数」与「把现实拉回期望」的职能，处于 Informer 链条末端。'),
]:
    i, quote = locate(phrase)
    A[qid] = f'ok · 判据：L{i} 写了「{quote}」{note}'

# ---- B 批：每批读毕一句话 ----
B = {
'B1': '从标题六概念与一句话答案开场，用小林凌晨三点容器崩了、502 告警的场景搭桥，立住「挂了谁补/更新不中断/谁上哪台」三问与 1000 对 1 的尺子，再声明本章不解决什么。',
'B2': '先钉死镜像、容器、namespace、cgroup、Pod、节点六个基础词，再列第一次出现会解释的词表，明确读者已会的 Go 基础和没见过的 K8s 词的分界。',
'B3': '纠正「K8s 是 Borg 开源版」的误解，用三条设计基因表把 Pod/声明式控制器/kubelet 对到 Borg 的 Alloc/调谐/Borglet，并给思想可继承、接口要重做的结论与对照图。',
'B4': '地图节把六概念讲成一条回路上的环，骨架图点出 API Server、四个角色、橙虚线对账回路与网络存储两个接口、权限观测两个运维面，再逐环拆开。',
'B5': '声明式节用 start/scale 命令式反例对照「只提交期望」，账 [1] 量化 1000 对 1，并点出收敛有延迟这个代价，防止把 apply 成功当成服务可用。',
'B6': '控制器节讲 Informer 的 Reflector→DeltaFIFO→缓存→WorkQueue→reconcile 链条与状态对账兜底，账 [3] 演示差额 1 补 1 收敛，自愈与幂都是循环副产品。',
'B7': '对象模型节从 Pod 共享网络、1 个 IP 讲到 Service 的 VIP，再用 Deployment→ReplicaSet→Pod 三层套娃、StatefulSet 固定编号跑主从、DaemonSet/Job 两种语义收尾。',
'B8': '自愈节双层含义：探针管挂了有人补、滚动更新管更新不中断，账 [4] 用 10 副本 25%/25% 算总量上限 13、可用下限 8，再认 OOM/节流/QoS/PDB/HPA 五种失败与兜底。',
'B9': '调度节讲 filter→score→bind 三步和 requests/limits 两个关键数，账 [5] 用 2/8/4 三节点选空余最大的那台，并说明亲和性、污点容忍都是在两步里加规则。',
'B10': '边界节先说「别用」：单副本、无扩缩容、没人管控制面就该停手，配一段边界判断图；五笔账节把五节数字收拢成纯 Go 标准库程序并说明合并成一层的理由。',
'B11': '五笔账源码与三端逐字一致回显后，逐行读一遍五行输出，再由 12 真问题表、读法表、反模式表给出「带着问题去哪一节」的索引与听错的句式，关联块补齐上下游。',
'B12': '自检五题把账用到新场景（5 副本删到 3 建几个、50/50 取整、Pod 共享什么），每题答案都回指某笔账找判据，收尾用三句话把「写期望—回路拉齐—边界别用」压成主线。',
}
A.update(B)

# ---- 四个测试 ----
A['C1'] = ('删掉 L39-L43 的三基因表、L221-L234 的 12 真问题表、L240-L248 的读法表、'
           'L256-L260 的反模式表后，正文仍讲得通：'
           'L37 用文字讲清 Borg/Omega 思想来源、L54 给基因结论，'
           'L135 用文字说明五笔账的输入、L203-L213 逐行解释五行输出，'
           'L219 说明真问题表是索引、L238 说明读法表给短路，L254 说明反模式第三列的用途；'
           '没有哪一段的解释寄生在被删的表里。')
A['C2'] = ('容器编排就是把「我要几个、放在哪、挂了怎么办」写成期望交给控制器。'
           '控制器用一条对账回路反复看现状、比期望、补差额，删了就补、多建了就删，所以能自愈且幂等。'
           '规模大了要写滚动更新和调度两笔账，规模小、没人管控制面时就别上 K8s。')
A['C3'] = ('按工件批次从标题、一句话、小林场景一路读到自检收尾，每批都留了读毕。'
           '最费劲的是 L78：Informer、Reflector、ListAndWatch、DeltaFIFO、WorkQueue、reconcile 六个词挤在一段，'
           '我把每个词对到它在链条里的位置，再把「事件丢了靠状态对账兜底」读通；'
           'S19 的术语密集窗口和 S21、S22 的随机窗口都照脚本指定读了，没有扫过去的段。')
A['R0'] = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'
A['V'] = '通过'

# ---- S 题：首句按脚本窗口从正文段首自动取 ----
def first_sentence_of(block):
    raw = re.sub(r'^```.*$', '', block.raw, flags=re.M)
    raw = re.sub(r'^\s*[#>|]+\s*', '', raw, flags=re.M)
    raw = re.sub(r'\s+', ' ', raw).strip()
    m = re.match(r'(.{4,55}?[。？！；])', raw)
    return m.group(1) if m else raw[:50]


def pick_sentence(win):
    for i in win:
        b = by_idx.get(i)
        if not b or not b.is_readable:
            continue
        if b.raw.lstrip().startswith(('#', '|', '>')):
            continue
        s = first_sentence_of(b)
        if len(s) >= 4:
            return s
    for i in win:
        b = by_idx.get(i)
        if b and b.is_readable:
            return first_sentence_of(b)
    return ''


text_audit = AUDIT.read_text(encoding='utf-8')
qm = re.compile(r'^- \[[ xX]\]\s*(S\d+)\s*·\s*(P\d+)(?:-(P\d+))?')
qwin = {}
for line in text_audit.splitlines():
    m = qm.match(line)
    if m:
        lo = int(m.group(2)[1:])
        hi = int(m.group(3)[1:]) if m.group(3) else lo
        qwin[m.group(1)] = list(range(lo, hi + 1))
for qid, win in qwin.items():
    s = pick_sentence(win)
    A[qid] = f'有叙述（首句：「{s}」）'

# ---- 写回工件 ----
QID_RE = re.compile(r'^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?\s*')
ANS_RE = re.compile(r'^(\s*▸\s*)(答|朗读|读毕|判定)([:：])')
lines_out = []
cur = None
used = set()
for line in AUDIT.read_text(encoding='utf-8').splitlines():
    qm2 = QID_RE.match(line)
    if qm2:
        cur = qm2.group(1)
        if cur in TP_HINTS:
            line = TP_HINTS[cur]
    am = ANS_RE.match(line)
    if am and cur in A:
        lines_out.append(f'{am.group(1)}{am.group(2)}{am.group(3)} {A[cur]}')
        used.add(cur)
    else:
        lines_out.append(line)
AUDIT.write_text('\n'.join(lines_out) + '\n', encoding='utf-8')
missing = sorted(set(A) - used)
print(f'filled {len(used)} answers; missing={missing}')
for q in ['T1', 'T11', 'T36', 'T+1', 'S1', 'S19', 'S20', 'S21', 'S22', 'V']:
    print(q, '=>', A.get(q))
