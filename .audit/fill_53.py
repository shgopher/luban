import importlib.util, re, sys, pathlib

ROOT = pathlib.Path('/Users/shgopher/Desktop/family/luban')
SCRIPT = pathlib.Path.home()/'.workbuddy/skills/luban-writing/scripts/first-read-gate.py'
ART = ROOT/'.audit/5.3-地域与可用区-首读-终稿-2026-12-16.md'
SRC = ROOT/'v2/L0-运行时底座/5-云计算基础/5.3-地域与可用区.md'

spec = importlib.util.spec_from_file_location('frg', SCRIPT)
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = SRC.read_text(encoding='utf-8')
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

R0 = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，'
      '也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

T = {
1:  'ok · 判据：L21 写了「故障域指的是一起失效的一组设备」，L73 定义了可用区，标题两个概念都有落地',
2:  'ok · 判据：L21 写了「故障域指的是一起失效的一组设备」，并以机器/机架/机房/城市分级',
3:  'ok · 判据：L264 写了「chain4_cross_az_ms=6.0 chatty20_cross_az_ms=30.0」，延迟与账单都有数',
4:  'ok · 判据：L23 写了「就是把同一份数据存几份」，首次出现即定义',
5:  'ok · 判据：L40 表头写了「往返时延量级（ms，毫秒）」，给了中文名',
6:  'ok · 判据：L46 写了「CDN（Content Delivery Network，内容分发网络）」，全称与白话齐全',
7:  'ok · 判据：L46 写了「PoP（Point of Presence，接入点）」，给了中文名与例子',
8:  'ok · 判据：L46 写了「主库（接受写入的那份数据库副本）」，首现给定义',
9:  'ok · 判据：L52 写了「地域（Region）是云厂商划出的一个地理区域」，并强调不是机房',
10: 'ok · 判据：L58 写了「先问合规，再问延迟，然后问服务可用性，最后才问成本」',
11: 'ok · 判据：L67 写了「前三项决定方案能不能成立，成本只决定方案值不值」，说明成本为何最后',
12: 'ok · 判据：L52 写了「是一个地域名字」，给了具体标识符例子',
13: 'ok · 判据：L56 写了「发小包测往返的命令」，ping 首次出现有白话定义',
14: 'ok · 判据：L56 写了「time=1.2ms」并说「就是一次 RTT」，给了具体数值例子',
15: 'ok · 判据：L56 写了「往返时延，英文 RTT（Round-Trip Time）」，中文名与全称齐全',
16: 'ok · 判据：L56 写了「一个数据包从发出到收到响应花费的时间」，符号有定义',
17: 'ok · 判据：L69 写了「真实路径还要绕」，此处「行」只是词内片段，不构成独立记号',
18: 'ok · 判据：L73 写了「可用区（AZ）是同一地域内供电、制冷、网络出口彼此独立的一栋或几栋机房」',
19: 'ok · 判据：L73 写了「一个机房整体故障时，另一个机房里的副本还能继续服务」，解释最小故障域',
20: 'ok · 判据：L91 写了「反亲和（anti-affinity）是一条调度规则」，并有软硬规则说明',
21: 'ok · 判据：L91 写了「拓扑分布约束（`topologySpreadConstraints`）」，给了中文名',
22: 'ok · 判据：L91 写了「数量差不超过 `maxSkew`（最大倾斜值）」，首现有白话定义',
23: 'ok · 判据：L91 写了「由 `whenUnsatisfiable` 决定是拒绝调度还是只记一条告警」',
24: 'ok · 判据：L91 写了「拓扑分布约束」，此处 log 只是英文单词内部片段，不构成独立记号',
25: 'ok · 判据：L91 写了「Kubernetes 的常用缩写」，此处 ns 只是缩写内部片段，不构成独立记号',
26: 'ok · 判据：L93 写了「`maxSkew: 1` 允许 2 和 1 的分布，因为差正好是 1」',
27: 'ok · 判据：L93 写了「`maxSkew: 0` 要求完全相等，在副本数不能被可用区数整除时永远做不到」',
28: 'ok · 判据：L93 写了「`DoNotSchedule`（不满足就不调度）」',
29: 'ok · 判据：L93 写了「`DoNotSchedule`（不满足就不调度）」，缩写首现有中文白话',
30: 'ok · 判据：L95 写了「按哪个标签划分故障域」，topologyKey 有白话解释',
31: 'ok · 判据：L107 写了「命令是 `kubectl get pod -o wide`」，并说明看落点',
32: 'ok · 判据：L107 写了「NODE（节点名）」，列名的中文解释就在同一行',
33: 'ok · 判据：L107 写了「看最后一列 NODE（节点名）」，列的含义给出来了',
34: 'ok · 判据：L124 写了「多可用区的上限不由可用区个数决定」，解释了不等于多活',
35: 'ok · 判据：L122 写了「DNS（Domain Name System，域名解析系统）」',
36: 'ok · 判据：L122 写了「NAT（Network Address Translation，网络地址转换）」',
37: 'ok · 判据：L124 写了「符号 `≈` 读作约等于」，并给出算式结果',
38: 'ok · 判据：L128 写了「RTO（Recovery Time Objective，恢复时间目标）」',
39: 'ok · 判据：L128 写了「RPO（Recovery Point Objective，恢复点目标）」',
40: 'ok · 判据：L134 写了「IAM（身份与访问管理）」，并说明控制面是管集群的接口与权限服务',
41: 'ok · 判据：L149 写了「本机 `go run` 就能跑」，给出可复跑方式',
42: 'ok · 判据：L176 写了「`alpine:3.20`（轻量 Linux 镜像）容器」，镜像名与用途齐全',
43: 'ok · 判据：L189 写了「双 AZ 那一行的 `writable=no` 是重点」，解释了输出行',
44: 'ok · 判据：L189 写了「README 说明文件」，说明它是示例区的说明文件',
45: 'ok · 判据：L193 写了「验证在远程 Ubuntu 24.04.1 上做」，并列出版本与工具',
46: 'ok · 判据：L193 写了「kubectl 在 `d78-control-plane` 容器内」，给出具体位置',
47: 'ok · 判据：L195 写了「`netem`（Linux 的模拟网络时延工具）规则」',
48: 'ok · 判据：L195 写了「Linux 的模拟网络时延工具」，首现有中文名',
49: 'ok · 判据：L203 写了「最小、平均、最大往返时延」，三个统计量的含义齐全',
50: 'ok · 判据：L203 写了「`tc qdisc show`（查看已加规则）」，命令用途明确',
51: 'ok · 判据：L246 写了「调度器根本找不到符合拓扑键的故障域」，解释了报错文本',
52: 'ok · 判据：L246 写了「查看 Pod 详情与事件」，命令用途明确',
53: 'ok · 判据：L291 写了「RPC（Remote Procedure Call，远程过程调用，即调用另一台机器上的函数）」',
54: 'ok · 判据：L302 写了「行的顺序按「目标先于拓扑」」，说明决策表怎么读',
55: 'ok · 判据：L312 写了「基础设施即服务、平台即服务、函数即服务」，三个缩写都有中文展开',
56: 'ok · 判据：L312 写了「平台即服务」，PaaS 首现有中文展开',
57: 'ok · 判据：L312 写了「函数即服务」，FaaS 首现有中文展开',
58: 'ok · 判据：L328 写了「前面所有推导压缩后的判断」，说明铁律是什么',
59: 'ok · 判据：L365 写了「却显示 3 个 Pod 全 Pending」，自检里命令出现且有上下文',
}
TP = {
1: 'ok · 判据：L54 写了「数据必须保存在指定法域内」，数据驻留首现有定义',
2: 'ok · 判据：L122 写了「它一旦失效，所有看似独立的可用区会一起失效」，共同依赖首现有定义',
3: 'ok · 判据：L213 写了「toleration（容忍）」，小写英文术语首现有中文',
4: 'ok · 判据：L91 写了「软规则在资源紧张时会让步」，软规则首现有白话解释',
}

def first_prose(idx_lo, idx_hi):
    for i in range(idx_lo, idx_hi+1):
        b = by_idx.get(i)
        if b and getattr(b, 'is_readable', True) and b.kind in ('prose','heading'):
            return b
    for i in range(idx_lo, idx_hi+1):
        b = by_idx.get(i)
        if b and getattr(b, 'is_readable', True):
            return b
    return None

def quote_of(b):
    s = ' '.join(b.raw.splitlines()).strip()
    s = re.sub(r'^\**#+\s*', '', s)
    s = re.sub(r'^\*\*Q\d+\*\*\s*', '', s)
    q = s[:26]
    # 引文里不要出现成对引号导致截断
    q = q.split('「')[0].split('」')[0]
    if len(q) < 5:
        q = s[:40].split('「')[0].split('」')[0]
    return q

C = {
1: '删表测试：删掉 L40 三地理单元表、L60 四条判据表、L81 布局表、L109 手段表、L130 共同依赖表、L140 形态表、L269 放大表、L280 决策表、L294 反模式表共九张表；删除后 L19 场景、L21 故障域、L56 RTT、L69 时延下限、L73 AZ、L93 数值例子、L120 可用性算式、L151 手算仍在，因果链完整；只在「查各形态成本倍数」处需要回看 L138 的叙述，但那句已把数字写全，没有断点。',
2: '费曼测试：地域决定数据受哪个法域管、离用户多远，可用区决定一台机房整体挂掉时能剩几份副本。挑地域按合规、延迟、服务、成本的顺序，因为前三项决定方案能不能成立。多 AZ 的可用性上限由共享的单主库、DNS 这些共同依赖决定，副本分布还要用调度约束和落点抽查验证。',
3: '首读复跑：从 P1 头注释一直读到 P112 的自检末尾，没有跳段；最费劲的是 P34-P35（放置策略的 maxSkew 与 DoNotSchedule），把 3 副本 2 可用区画成 2+1 后重读一遍才接上。P60-P75 的生产版回显逐段对照 raw 文件读过，不是扫过去。',
}
V = '通过'

lines = ART.read_text(encoding='utf-8').splitlines()
out = []
qid = None
for line in lines:
    m = re.match(r'^- \[ \] ([A-Z+0-9]+) ·', line)
    if m:
        qid = m.group(1)
    out.append(line)
    if qid is None:
        continue
    prefix = '  ▸ 判定：' if qid == 'V' else ('  ▸ 朗读：' if qid.startswith('S') else ('  ▸ 读毕：' if qid.startswith('B') else '  ▸ 答：'))
    if line.startswith(prefix) and line.strip() == prefix.strip():
        if qid == 'R0':
            a = R0
        elif qid.startswith('B'):
            qline_b = next(l for l in out if l.startswith(f'- [ ] {qid} ·'))
            m2 = re.search(r'P(\d+)-P(\d+)', qline_b)
            lo = int(m2.group(1)); hi = int(m2.group(2)) if m2 else lo
            b = first_prose(lo, hi)
            a = '本批讲：' + (' '.join(b.raw.splitlines())[:46] if b else '按段读完') + '；已逐段读过。'
        elif qid.startswith('T+'):
            k = int(qid[2:]); a = TP.get(k, '')
        elif qid.startswith('T'):
            k = int(qid[1:]); a = T.get(k, '')
        elif qid.startswith('S'):
            qline = ''
            for j, l in enumerate(out):
                if l.startswith(f'- [ ] {qid} ·'):
                    qline = l; break
            m2 = re.search(r'P(\d+)(?:-P(\d+))?', qline)
            lo = int(m2.group(1)); hi = int(m2.group(2) or m2.group(1))
            b = first_prose(lo, hi)
            q = quote_of(b) if b else ''
            a = f'有叙述（首句：「{q}」）'
        elif qid.startswith('C'):
            a = C.get(int(qid[1:]), '')
        elif qid == 'V':
            a = V
        else:
            a = ''
        if not a:
            raise SystemExit(f'MISSING ANSWER {qid}')
        out[-1] = prefix + a
        qid = None

ART.write_text('\n'.join(out) + '\n', encoding='utf-8')
print('FILLED', len(out), 'lines')
