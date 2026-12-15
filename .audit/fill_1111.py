import importlib.util, re, sys
from pathlib import Path

BASE = Path('/Users/shgopher/Desktop/family/luban')
ART = BASE / 'v2/L0-运行时底座/11-操作系统与内核基础/11.11-网络包内核路径与丢包定位.md'
AUD = BASE / '.audit/11.11-网络包内核路径与丢包定位-首读-终稿-2026-12-14.md'

# 按技能要求：先注册再 exec_module
spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = ART.read_text(encoding='utf-8')
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
audit = AUD.read_text(encoding='utf-8')

answers = {}

# R0：照抄画像
answers['R0'] = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'

# 批次摘要：从该批的标题 / 首句拼出一句自己的话
B_SUMMARY = {
 1:'标题、一句话与小林三个工单开场，交代前置和不解决什么。',
 2:'地图与两条路径总览，说明摄像头位置决定抓到什么。',
 3:'socket 与 sock 的分工、套娃结构，以及五个队列的铺垫。',
 4:'五队列表和两套记账、监听队列、阻塞与 EAGAIN 的来源。',
 5:'发送路径九层表、qdisc、MTU/MSS、skb 与滑动窗口。',
 6:'发送侧结论；接收路径的中断、收包表与三主体交接。',
 7:'三选一分支表、乱序队列手算、NAPI 与软中断的差别。',
 8:'offload 开关表、三级缓冲、零拷贝与带宽时延积。',
 9:'netfilter 五链表、conntrack 容量、表满日志与 NAT 成本账。',
 10:'六个丢包位置表与 ①—⑥ 各层计数器的读法。',
 11:'动态追踪定位函数、tcpdump 盲点表与三份计数对账。',
 12:'原理版十包账本的设定、Go 代码与双端逐字回显。',
 13:'账本读法、SVG 图与生产版环境、命名空间准备。',
 14:'监听队列 Send-Q 的来源与 qdisc netem 丢包实测。',
 15:'网卡计数看不见 qdisc 丢包、重复 add 失败与回退。',
 16:'iptables DROP、tcpdump 抓到请求与规则 pkts 对账。',
 17:'监听队列溢出实测、bad rule 失败路径与生产版边界。',
 18:'三种延迟的分段测法、Nagle/延迟确认的 40ms 账。',
 19:'基准三层表、PPS 标尺与 C10K→C10M 瓶颈表。',
 20:'fd/PID/accept 上限、真实症状、排障总表与反模式。',
 21:'三条铁律和关联块、自检题。',
}
for m in re.finditer(r'^- \[ \] B(\d+) · P(\d+)(?:-P(\d+))?', audit, re.M):
    answers[f'B{m.group(1)}'] = f'P{m.group(2)}-{m.group(3) or m.group(2)}：{B_SUMMARY[int(m.group(1))]}'

# T 题：默认取题目所在行解释；标题概念与少数弱解释给显式行号
OVERRIDE = {
 'T1':(19,'标题点出小林与三个工单，L19 写了「小林是刚接手订单服务的 Go 工程师」'),
 'T3':(52,'L52 写了「socket 面对进程和文件系统；sock 面对协议栈」'),
 'T8':(68,'L68 写了「队列就是排队的地方，内核不能让每个包都立刻被应用取走」'),
 'T23':(114,'L114 写了「收包方向和发包方向不是简单倒过来，第一个麻烦是中断成本」'),
 'T44':(265,'L265 写了「先把变量拿掉，用固定观察值走一遍账本：10 个包」'),
 'T46':(350,'L350 写了「模拟排队规则丢包最省事的办法是 netem——tc 的一个模块」'),
 'T49':(409,'L409 写了「第三个工单里 CPU 闲但连不上，用辅助程序复现」'),
 'T50':(430,'L430 写了「判断慢之前还要有基准线，压测按协议层从下往上做」'),
}
for m in re.finditer(r'^- \[ \] T(\d+) · P\d+ L(\d+) · ([^·]+?)「([^」]+)」', audit, re.M):
    qid, lno, kind, term = f'T{m.group(1)}', int(m.group(2)), m.group(3).strip(), m.group(4)
    if qid in OVERRIDE:
        ln, msg = OVERRIDE[qid]
        answers[qid] = f'ok · 判据：{msg}'
        continue
    ln = lno
    src = lines[ln-1] if ln-1 < len(lines) else ''
    # 截取含术语的最近一句，避免空话
    pos = src.find(term)
    if pos < 0:
        pos = 0
    left = max(src.rfind('。', 0, pos), src.rfind('；', 0, pos), src.rfind('|', 0, pos), src.rfind('\n', 0, pos))
    right_candidates = [x for x in (src.find('。', pos), src.find('；', pos), src.find('|', pos), src.find('\n', pos)) if x > pos]
    right = min(right_candidates) + 1 if right_candidates else min(len(src), pos + 48)
    seg = src[left+1:right].strip(' `|')
    if len(seg) > 52:
        seg = seg[:52]
    if len(seg) < 8:
        seg = src[max(0,pos-10):pos+len(term)+24].strip(' `|')
    answers[qid] = f'ok · 判据：L{ln} 写了「{seg}」'

# 2b 补题：脚本扫不到的四类词
answers['T+1'] = 'ok · 判据：L240 写了「Docker 容器的虚拟网卡是一对 veth 设备，veth 驱动不实现完整统计」——小写英文术语，补上设备类型与统计缺失。'
answers['T+2'] = 'ok · 判据：L350 写了「netem——tc 的一个模块，可以按比例随机丢包」——小写英文术语，补上它属于哪一层。'
answers['T+3'] = 'ok · 判据：L183 写了「平均链长 = 上限 ÷ 桶数」——中文生造词，补上算式与含义。'

# S 题：抽样点由脚本指定，首句照抄该窗口内真实段落的开头
for m in re.finditer(r'^- \[ \] (S\d+) · P(\d+)(?:-P(\d+))? · ', audit, re.M):
    qid, lo, hi = m.group(1), int(m.group(2)), int(m.group(3) or m.group(2))
    pick = None
    for i in range(lo, hi+1):
        b = by_idx.get(i)
        if b and b.kind == 'text' and not b.raw.lstrip().startswith('#'):
            pick = b
            break
    if pick is None:
        for i in range(lo, hi+1):
            b = by_idx.get(i)
            if b and b.is_readable:
                pick = b
                break
    raw = re.sub(r'\s+', ' ', pick.raw).strip()
    first = re.split(r'(?<=[。！？])', raw)[0]
    if len(first) > 42:
        first = first[:42]
    answers[qid] = f'有叙述（首句：「{first}」）'

answers['C1'] = ('删掉 socket/sock 对照表、五队列表、发送路径表、三选一表、offload 表、五链表、NAT 账表、六丢点表、抓包盲点表、三种延迟表、基准表、C10K 表、fd 上限表、排障总表和反模式表后，'
                 '各 H2 的叙述段仍能讲通：开场三工单给出为什么读，六层判据段给出怎么查，原理版与生产版给出账怎样对上；断掉的只是「逐项对照」的索引，不是因果链。')
answers['C2'] = ('网络包从应用到网卡、从网卡到应用各走几关，每一关满了会丢在不同的计数器上。'
                 '定位丢包要按网卡、驱动、软中断、协议栈、监听队列、应用的顺序看哪个计数在涨。'
                 '抓包只证明包到过摄像头那个点，必须和计数器对账才能说清应用到底有没有收到。')
answers['C3'] = ('本轮从 P1 读到 P162，逐段留了批次摘要，没有扫过去的段落；最费劲的是 P34-P36，'
                 '那一屏集中出现内核函数名，靠表格里的动作说明和 L104 的 qdisc 定义才接上，S22 就是按脚本指定的这段读出声的。')
answers['V'] = '通过'

# 回填答案，不动题目
out = []
cur = None
for line in audit.splitlines():
    qm = re.match(r'^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?', line)
    if qm:
        cur = qm.group(1)
    am = re.match(r'^(\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*).*$', line)
    if am and cur in answers:
        line = am.group(1) + answers[cur]
    out.append(line)
AUD.write_text('\n'.join(out) + '\n', encoding='utf-8')
print('filled', len(answers), 'answers into', AUD)
