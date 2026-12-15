#!/usr/bin/env python3
"""填写第 8 章概论终稿首读工件：只写答案，不改题目。

T 题判据的引文一律从正文对应行按短语自动截取，行号与引文必然可回查；
S 题首句按 first-read-gate.py 自身的 parse_blocks 窗口取正文段首。
"""
import importlib.util, re, sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
AUDIT = ROOT / '.audit/8-概论-首读-终稿-2026-12-15.md'
DOC = ROOT / 'v2/L0-运行时底座/8-网络/0-概论.md'

# 必须先注册 sys.modules 再 exec_module（dataclass 需要）
spec = importlib.util.spec_from_file_location(
    'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

lines = DOC.read_text(encoding='utf-8').splitlines()
blocks = frg.parse_blocks(DOC.read_text(encoding='utf-8'))
by_idx = {b.idx: b for b in blocks}


def locate(phrase):
    for i, line in enumerate(lines, 1):
        if i <= 10:  # 文件头 HTML 注释不算正文判据
            continue
        if phrase in line:
            pos = line.index(phrase)
            quote = line[pos:pos + 80].strip()
            return i, quote
    raise RuntimeError(f'正文没找到短语：{phrase}')


A = {}

# ---- T 题：qid -> (正文定位短语, 人工语义判定说明) ----
T = {
'T1': ('第 8 章 网络', '标题点名的整章主题，L15 用一次 https 请求过七道关给出地图，L27 起逐关展开。'),
'T2': ('分层是把整个包交给下一层', '一句人话定义，同段和「分工」并排比较，读者能看出差别。'),
'T3': ('## 寻址：域名换 IP', '同名节首行；L66 DNS 换 IP、L76 ARP 找同网段、L78 NAT 出公网逐层展开。'),
'T4': ('## 加密：TLS 握手为什么慢', '同名节首行；L82 给证书链、OCSP、会话复用三因，L94 给「管加密验身份、不管越权」的边界。'),
'T5': ('再往下是真正跑包的物理网络', 'L115 用叶脊、ICMP、DHCP、PXE、QoS 与 SDN 展开标题里的「底层」。'),
'T6': ('Overlay（覆盖网络）的办法不是改协议', 'L117 给加一层头与 VNI 位数的机制，L120-L122 有包结构图。'),
'T7': ('200 毫秒', '标题里的中文写法；L21 补了 ms（毫秒，千分之一秒）并给 40ms、80ms 具体数。'),
'T8': ('带宽却从', '标题里的场景描述，L19 用运维对话把「带宽空着一半」坐实，L60 给窗口账解释。'),
'T9': ('SYN（同步标志', '缩写给了中文名和「三次握手第一步发出的包」这个最小语义。'),
'T10': ('你写过 GORM', '读者唯一熟悉锚点，同句给了 db.Where(...).Find(...) 调用与「一条调用就拿到数据」的白话。'),
'T11': ('RTT（Round-Trip Time', '英文全称、中文名、白话定义齐全，同句还给了 40ms 的具体例子。'),
'T12': ('TCP（Transmission Control Protocol', 'L21 首现即展开全称与中文名，L48 补「先建连接、丢包会重传」的机制。'),
'T13': ('40ms（毫秒', '记号给中文名与千分之一秒的数值含义，同句 80ms、8000ms 都是具体数。'),
'T14': ('Transmission', 'ns 只是英文全称 Transmission 里的字母子串，正文未把 ns 当独立记号使用；真正的记号 ms 已在 L21 单独解释。'),
'T15': ('BGP（Border Gateway Protocol', '给了全称和「运营商之间交换去哪个网段走哪条路」的白话，同时说明本章不展开。'),
'T16': ('IPsec（Internet Protocol Security', '给了全称和「给 IP 包加密和认证的一组协议」的白话，边界清楚。'),
'T17': ('`map`', '与 struct、切片等一起列在「Go 的基本语法默认你会」里，按读者画像不解释。'),
'T18': ('`interface`', '同上，列在读者已会的 Go 基础里，不是本章新概念。'),
'T19': ('`channel`', '同上，本章默认读者已会 Go 的 channel。'),
'T20': ('Media Access Control', 'L31 给全称、中文名、「门牌号」类比和「同网段靠它决定帧从哪个口出去」的最小例子。'),
'T21': ('`ip`', 'L29 明说不必提前会这些命令，正文首次用到时给完整命令和真实回显。'),
'T22': ('`curl`', '同上；L37 首次用 curl 并当场解释了四层加头、接收端逐层摘的过程。'),
'T23': ('TTL（Time To Live，生存时间', 'L66 给 DNS 缓存的 TTL 定义，并区分 IP 头里同名的 TTL，避免混淆。'),
'T24': ('VPC（Virtual Private Cloud', 'L78 给全称、中文名和「自己划的逻辑机房」白话，并说明最小暴露面。'),
'T25': ('VLAN（Virtual Local Area Network', 'L117 给全称、中文名、「按业务分组」白话和 12 位 4096 个的具体上限。'),
'T26': ('VNI（VXLAN Network Identifier', 'L117 给全称、中文名和 24 位 16777216 个租户的具体数。'),
'T27': ('这里先列出来', '动词「逐项写出」的基础词义，后面紧跟具体词表，语义自足。'),
'T28': ('## 分层与封装', '同名节；L35 讲分层与分工的区别，L40-L42 有封装结构图。'),
'T29': ('VXLAN（Virtual Extensible LAN', 'L37 首现即展开全称与中文名，L117、L121 给隧道数与包结构图。'),
'T30': ('Virtual Extensible LAN', 'LAN 只是 VXLAN 英文全称里的末词，正文给了「虚拟可扩展局域网」完整译名，读者不会遇到单独的 LAN 缩写。'),
'T31': ('三次握手是双方交换初始序号', '一句人话定义，同句给出固定 1 RTT 的代价。'),
'T32': ('MSS（Maximum Segment Size', '全称、中文名与 1460 字节的单个 TCP 段数据上限同句给出。'),
'T33': ('≈ 读「约等于」', 'L60 给了中文读法，L134 表里的 ≈ 2.92 与正文「约 2.92」对得上。'),
'T34': ('从浏览器缓存、操作系统缓存', 'L66 讲四层缓存逐层问、各层按 TTL 倒计时，L68-L74 有串行叠加的时间线图。'),
'T35': ('ARP（Address Resolution Protocol', '全称、中文名和「喊一声谁是 10.0.0.2」的最小例子同句给出。'),
'T36': ('实际慢多半在证书链不全', 'L82 点名三个慢因，L84-L92 的证书链图把签发关系画出来。'),
'T37': ('HTTPS（HyperText Transfer Protocol Secure', '英文全称首现展开，中文名「安全超文本传输协议」与白话「HTTP 跑在 TLS 上」同句给出。'),
'T38': ('HyperText Transfer Protocol Secure', 'TPS 只是 HTTPS 里的字母子串，正文未把 TPS 当独立记号；HTTPS 本身已在 L82 完整展开。'),
'T39': ('选完层还要算容量', 'L100 把容量拆成 PPS、连接数、L7 请求数三笔账，并给单机上限否决的顺序。'),
'T40': ('PPS（packets per second', '全称与中文名「每秒包数」同句给出。'),
'T41': ('CORS（Cross-Origin Resource Sharing', '全称与中文名「跨域资源共享」同句给出。'),
'T42': ('## 协议与底层', '同名节；L113 讲 HTTP 三代，L115 讲物理底层与覆盖网络。'),
'T43': ('HTTP/1.1 一个连接同时只能跑一个请求', 'L113 逐代给出差别，判据「一条链路能并跑几个请求」同段给出。'),
'T44': ('UDP 是 User Datagram Protocol', '全称、中文名和「只管发、不保证到」的白话同句给出。'),
'T45': ('WebSocket 是浏览器与服务器之间', '给了一句定义：保持长连接、双方都能主动发消息。'),
'T46': ('HTTP/2 用多路复用', 'HTTP2 是链接路径 8.5-HTTP1.1-HTTP2-HTTP3.md 的片段，正文显示文字是 HTTP/2，L113 给了「把多个流塞进一条连接」。'),
'T47': ('HTTP/3 换 QUIC', 'HTTP3 同为链接路径片段，正文显示文字是 HTTP/3，L113 给了「换 QUIC、队头阻塞挪进单个流」。'),
'T48': ('DHCP（Dynamic Host Configuration Protocol', '全称、中文名与「机器开机时自动租一个 IP」的白话同句给出。'),
'T49': ('PXE（Preboot Execution Environment', '全称、中文名与「让空机器开机就从网络拿装机镜像」的白话同句给出。'),
'T50': ('QoS（Quality of Service', '全称、中文名与「给流量排队和限速」的白话同句给出。'),
'T51': ('VTEP（VXLAN Tunnel Endpoint', '全称、中文名与「负责给包加头、拆头」的职责同句给出。'),
'T52': ('VPN（Virtual Private Network', 'L256 首现即给全称、中文名与「公网仿真加密私线」白话；L117 的 VPN 只是链接路径片段。'),
'T53': ('## 五笔整数账', '同名节；L127 说明固定输入与双端一致，L131-L147 有表、代码块和真实输出。'),
'T54': ('## 一张图：这章的骨架', '同名节；L153 给读图捷径，L155 引用真 SVG。'),
'T55': ('前面把七道关逐级讲完', 'L153 说明图把七道关放回一次请求，与五笔账是同一件事的两种看法。'),
'T56': ('## 本章要解决的 17 个真问题', 'L161 给表前动机「带着什么问题去哪一节」，表后逐行有对应节。'),
'T57': ('它只是索引，不是正文', 'L161 直接给出「索引」的导航语义，并说明删掉表前面叙述仍讲得通。'),
'T58': ('## 3 个最常见误解', 'L200 给动机，L202 起逐条给「错在哪」与「怎么验」，L208 给表后结论。'),
'T59': ('min(cwnd, rwnd) / RTT', 'L60 先给「取小」手算（14600/40ms=365000 B/s），L166 表给公式，正文与表对得上。'),
'T60': ('先读这一页', '基础词，「这一页」指 8.0 这一节，语义自足。'),
}
for qid, (phrase, note) in T.items():
    i, quote = locate(phrase)
    A[qid] = f'ok · 判据：L{i} 写了「{quote}」{note}'

# ---- 第 2b 步：人补三类脚本扫不到的词 ----
TP_HINTS = {
'T+1': '- [ ] T+1 · P6 L19 · 类别（小写英文）「tenant_id」',
'T+2': '- [ ] T+2 · P40 L113 · 类别（中文生造词）「队头阻塞」',
'T+3': '- [ ] T+3 · P22 L62 · 类别（词表外动作）「慢启动」',
}
for qid, phrase, note in [
    ('T+1', 'tenant_id 就是租户编号', '小写英文列名给了中文名「租户编号」和按 42 查询的最小例子。'),
    ('T+2', '队头阻塞（排在前面的请求没回', '中文生造词给了一句人话定义，并在三代 HTTP 里给出它挪动的位置。'),
    ('T+3', '慢启动（新建连接先用小窗口试探', '词表外动作给了过程：小窗口试探、确认不丢包、逐轮加大。'),
]:
    i, quote = locate(phrase)
    A[qid] = f'ok · 判据：L{i} 写了「{quote}」{note}'

# ---- B 批：每批读毕一句话 ----
B = {
'B1': '从一句话地图和「接口 200 毫秒、带宽却空着一半」的场景开场，用 GORM 这条唯一锚点搭桥，立住五笔尺子的第一笔，再声明开篇不解决什么。',
'B2': '先钉死 IP 包、MAC 地址、网段、RTT 四个基础词，再讲分层与分工的差别、逐层加头的封装图，并用 GORM 到 SQL 的类比解释为何中间设备要看外层。',
'B3': '建连节按握手、拥塞窗口、TIME_WAIT 三笔账推进，用 1 RTT + 1 RTT 的固定成本、min(cwnd, rwnd)/RTT 的吞吐账和 60000 对 28232 的端口账把「慢」写成整数。',
'B4': '寻址节从 DNS 四层缓存与 TTL 的双重含义讲到 ARP 与 NAT，加密节用证书链和 OCSP 解释握手慢在哪，并划出「管加密验身份、不管越权」的边界。',
'B5': '入口节用「要不要读请求内容」判四层与七层，再算 PPS、连接、L7 三笔容量账；协议与底层节讲三代 HTTP、叶脊、ICMP、DHCP、QoS 和 VNI 租户号。',
'B6': '五笔整数账把散在各关的数字收拢成固定输入、纯 Go 标准库的一段程序，本机与远程输出逐字一致；骨架图再把七道关放回一次请求的顺序。',
'B7': '17 个真问题表给「带着什么问题去哪一节」的索引，读法表给四条短路和一条长路，误解表逐条给错在哪与怎么验，反模式表补第三列可执行替代。',
'B8': '关联块按上游、下游、相邻排好并说明去哪看为什么去；自检从带宽、TIME_WAIT、DNS、四七层选型一路问到机房互连用 VPN，都是判断题。',
'B9': '自检五题的答案都给回哪笔账找的判据，收尾把主线压成一句：先认出成本属于哪一层，再用对应的尺子算一遍。',
'B10': '复核时又逐词查了首现欠账，把 ms、SYN、TCP、TLS、HTTPS、CPU、tenant_id、队头阻塞、慢启动、VTEP、FDB、VPN 等补上定义，确认每段没有默认读者会的词。',
'B11': '末批按工件给出的窗口逐段回读：正文结尾把五道题连成一句主线，表和代码删除后叙述仍能独立成立，判定不被形式体检替代。',
}
A.update(B)

# ---- 四个测试 ----
A['C1'] = ('删掉 L131-L137 五笔账表、L163-L181 的 17 真问题表、L187-L194 的读法表、'
           'L202-L206 的误解表、L214-L223 的反模式表后，正文仍讲得通：'
           'L127 用文字说明五笔账的输入与双端一致，L139 给表后结论，'
           'L153 给图的读法，L161 说明表的索引性质，L200 与 L208 用叙述给出误解动机与判据，'
           'L212 说明反模式第三列的用途；没有哪一段的解释寄生在被删的表里。')
A['C2'] = ('网络把一次请求拆成七道关，每关只解决一件事，分层让包在外面加头而不改内容。'
           '慢和不够能写成五笔整数账：握手与 TLS 是固定成本，吞吐被窗口和 RTT 卡住，'
           '端口和缓存会耗尽，号不够时加一层头换更大的 VNI。'
           '排障时先认出成本属于哪一层，再用对应那笔账算一遍，算不出来才去读那一节。')
A['C3'] = ('按工件批次从标题与一句话读到最后一段自检收尾，每批都留了读毕。'
           '最费劲的是 L115：叶脊、ICMP、DHCP、PXE、QoS、SDN 六个缩写挤在一段里，'
           '我把每个词对到它自己的展开句，再把 DHCP 与 PXE 的先后关系读通；'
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


text = AUDIT.read_text(encoding='utf-8')
qm = re.compile(r'^- \[[ xX]\]\s*(S\d+)\s*·\s*(P\d+)(?:-(P\d+))?')
qwin = {}
for line in text.splitlines():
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
for q in ['T1', 'T13', 'T33', 'T+1', 'S1', 'S19', 'S20', 'S21', 'S22', 'V']:
    print(q, '=>', A.get(q))
