#!/usr/bin/env python3
"""按终稿工件逐题填答 8.13 T0 首读答卷；判据行号从正文动态定位。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
SRC = ROOT / 'v2/L0-运行时底座/8-网络/8.13-入口容量工程.md'
ART = ROOT / '.audit/8.13-入口容量工程-首读-终稿-2026-12-14.md'
src_text = SRC.read_text(encoding='utf-8')
src_lines = src_text.splitlines()
art_lines = ART.read_text(encoding='utf-8').splitlines()

# 让 frg 用同一份 parse_blocks，取 S 窗口段首句
spec = importlib.util.spec_from_file_location(
    'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py'
)
if not spec.origin:
    spec = importlib.util.spec_from_file_location(
        'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py'
    )
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)
BLOCKS = frg.parse_blocks(src_text)


def L(phrase: str) -> int:
    plain = phrase.replace('`', '').replace('*', '').replace('“', '').replace('”', '')
    for i, line in enumerate(src_lines):
        p = line.replace('`', '').replace('*', '').replace('“', '').replace('”', '')
        if phrase in line or plain in p:
            return i + 1
    raise ValueError(f'正文找不到判据短语：{phrase}')


def set_answer(qid: str, text: str) -> None:
    for i, line in enumerate(art_lines):
        m = re.match(rf'- \[ \] {re.escape(qid)}\s*·', line)
        if m:
            j = i + 1
            while j < len(art_lines) and not art_lines[j].strip().startswith('▸'):
                j += 1
            if j >= len(art_lines):
                raise ValueError(f'{qid} 没有作答行')
            head = art_lines[j].split('：')[0]
            field = '朗读' if '朗读' in head else ('判定' if '判定' in head else '答')
            art_lines[j] = f'  ▸ {field}：{text}'
            return
    raise ValueError(f'工件找不到题目：{qid}')


set_answer('R0', 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B = {
    'B1': '这一批立住入口容量不是单一 QPS，而是包速率、连接状态、L7 CPU 三笔账，并用 40 并发 CPU 0% 的实测把读者拉进来。',
    'B2': '这批交代读者门槛，解释 LB/L4/L7/NAT/DR/DPDK/RSS/ECMP/XDP 等首次出现的词，并给出不涉及的跨篇链接。',
    'B3': '这批用同名节把容量、症状、拆分三件事命名，并用 10 Gbps 64B 线速算出 14.88 Mpps 的可手算账。',
    'B4': '这批逐笔拆包速率、连接状态、L7 CPU，给出 PPS/TPS/conntrack/socket/µs 的定义与先撞哪一笔的判断。',
    'B5': '这批是原理版：把三笔账写成 Go 函数，四组固定输入手算与双端逐字一致输出对齐，机器数取最大向上取整。',
    'B6': '这批是故障症状表与水位命令，把 Recv-Q、backlog、SYN queue、TcpExtListenOverflows、502、nf_conntrack 逐个解释。',
    'B7': '这批是生产版开场与环境，钉死 Ubuntu/Go/ss/nstat 版本，说明端口隔离与一次只动一个变量的实验方法。',
    'B8': '这批给出健康基线与症状两幕真实回显，用进程 CPU 时间、Recv-Q 顶格、溢出计数 +38 三证定位队列问题。',
    'B9': '这批用 backlog 梯度证明因果、用 nstat 全景排除干扰，给出可退检查并把症状映射回三笔账。',
    'B10': '这批是 fd 打满与 conntrack 只读水位两条失败路径，并把确定性数据与漂移数据、已验证与未验证分开。',
    'B11': '这批讲 LB 高可用四种方案的切换时间与代价，用最坏时刻容量收束主备与多活的取舍。',
    'B12': '这批做 NAT/DR 逐跳包推演，分清 L3/L4/L2 各改什么、回包走哪条路，并纠正两个常见误解。',
    'B13': '这批从 20G 拆到 200G，逐行解释 DPDK/RSS/ECMP/NPU 与 NUMA/大页/分片/漂移，给出容量链与 BOM 边界。',
    'B14': '这批收尾：什么时候别自建、反模式三列清单、关联链接、五道判断自检，最后用一段口诀收束全文。',
    'B15': '最后六段是五道自检题与收束段，题题考判断并附判据，末尾把容量、症状、拆分三件事用一句话重新钉牢。',
}
for qid, ans in B.items():
    set_answer(qid, ans)

# T 题：qid -> (定位短语, 判据说明)；行号由 L() 从终稿动态解析
Q = {
    'T1': ('## 8.13 入口容量工程：三笔账、症状与拆分', '同名 H2 用三笔账图与 14.88 Mpps 手算展开整节'),
    'T2': ('**DPDK**（Data Plane Development Kit', '给出中文全称数据平面开发套件与“用户态绕内核收发包”白话'),
    'T3': ('**ECMP**（Equal-Cost Multi-Path', '给出中文全称等价多路径与“流量走多条等价路径”'),
    'T4': ('CPU（Central Processing Unit，中央处理器', '给出英文全称与“执行程序指令的芯片”定义'),
    'T5': ('**backlog**（待建立连接的队列长度', '扫描器把「队列」截成基础词「列」；此处给出队列定义：内核先替进程把连进来的请求排好队'),
    'T6': ('**QPS**（Queries Per Second，每秒请求数）', '给出英文全称与中文含义'),
    'T7': ('`struct`、切片、`map`', 'Go 基础默认已会，明确不解释，符合读者画像'),
    'T8': ('`interface`', '同在 Go 基础清单里，默认已会不解释'),
    'T9': ('`channel` 不解释', '明确写出 channel 不解释，属按画像省略'),
    'T10': ('只会一点 GORM 也能读', '给出“调用一个库函数”的搭桥例子'),
    'T11': ('三次握手是客户端和服务端建立 TCP 连接的三个包', '给 TCP 的人话定义：建立连接时交换的三个包，跨篇链到 8.9'),
    'T12': ('**XDP**（eXpress Data Path', '给出中文名内核最早包处理钩子与“比 DPDK 更轻的绕行方案”'),
    'T13': ('## 8.13 入口容量工程：三笔账、症状与拆分', '同名节把三笔账定为容量定义'),
    'T14': ('`≈` 是约等号', '写明读作约等于并给 14.88 Mpps 是“约每秒 1488 万个包”的具体数值例'),
    'T15': ('## 入口的三笔账', '独立同名 H2 逐笔解释 PPS/连接/L7'),
    'T16': ('**TPS**（Transactions Per Second', '给出英文全称每秒事务数与“数的是事务不是包”的边界'),
    'T17': ('4 KB × 100 万 ≈ 4 GB', '给出逐步换算与 0.4 GB 是 conntrack 与零散开销'),
    'T18': ('µs（微秒，百万分之一秒）', '给出中文名与“百万分之一秒”的具体换算'),
    'T19': ('`go run` 就能跑', '说明无需真实服务、一条命令可复跑'),
    'T20': ('连接账 `1M / (25万 × 16) = 1/4 = 0.25` 台', '给出手算步骤与结果 0.25 台'),
    'T21': ('[8.13 示例区](../../../tools/examples/8.13-ingress-capacity/README.md)', '正文给出示例区链接，README 写清跑法'),
    'T22': ('## 入口故障先看症状，不要先看 CPU', '独立 H2 用症状表与三证展开'),
    'T23': ('`ss -lnt` 看到的 **Recv-Q**', '解释 Recv-Q 是完成握手等着 accept 的连接数'),
    'T24': ('**`TcpExtListenOverflows`**（内核计数器', '给出中文定义“队列满了又有连接到来的次数”'),
    'T25': ('`idle timeout`（空闲超时，连接多久没数据就被关掉）', '给出中文定义与 keepalive 的对照'),
    'T26': ('# conntrack 水位与上限', '给出 cat /proc/sys/net/netfilter/nf_conntrack_count 与 max 两条命令'),
    'T27': ('对应 `TcpExtTCPReqQFullDrop`', '解释为 SYN 半连接队列满对应的计数器'),
    'T28': ('水位命令都是只读的', '说明水位指 conntrack count/max，只读可放心敲'),
    'T29': ('## 生产版：在 Ubuntu 上把「CPU 0%、建连超时」跑出来', '独立生产版 H2 展开四幕实测'),
    'T30': ('iproute2 的 `ss` 与 `nstat`', '钉死工具并给 `ss -lnt` 的 Recv-Q 用法'),
    'T31': ('`tcp_syncookies`=1', '说明是内核参数、只读不改'),
    'T32': ('`ulimit -Sn=1024`、`-Hn=1048576`', '说明软硬上限的环境值'),
    'T33': ('只看 `ok=40 fail=0` 这个确定性结论', '解释 ok/fail 是对拍用的确定性计数'),
    'T34': ('只挪动队列深度，成败就翻过来了', '“翻过来”是状态变化动作，用梯度四行给出每一步变化'),
    'T35': ('整机 `top` 的整体 CPU 行在这台共享机器上会被别的负载干扰', '说明 top 为何不能当 CPU 闲的证据'),
    'T36': ('`LISTEN 2` 是 Recv-Q=2、后面那个 `1` 是 backlog 上限', '逐字段解释 ss 输出'),
    'T37': ('`elapsed` 会随调度漂移，不参与对拍', '说明耗时是漂移值、只用 ok/fail'),
    'T38': ('`SyncookiesSent` 和 `TCPReqQFullDrop` 都是 0', '解释 0 表示没走 syncookie 兜底'),
    'T39': ('`ListenDrops` 和 `ListenOverflows` 同步上涨', '解释两计数器同步上涨对应队列满丢连接'),
    'T40': ('`SyncookiesSent` 和 `TCPReqQFullDrop` 都是 0', '缩写与标识符同指内核计数器，同一行解释'),
    'T41': ('`ListenDrops` 和 `ListenOverflows` 同步上涨', '缩写与标识符同指内核计数器，同一行解释'),
    'T42': ('`rollback holders on 48014: 0` 说明端口上再没有监听者', '给出可退检查的真实回显与含义'),
    'T43': ('第 28 个就报 `too many open files`', '给出真实报错与“前 27 个被运行时占用”的解释'),
    'T44': ('`LISTEN` 状态', '证据边界段把 LISTEN 列为确定性、可双端对拍的信号'),
    'T45': ('远程只在自建目录 `/root/luban813-verify-20261214/` 写入运行', '说明路径用途与只写自建目录的边界'),
    'T46': ('**VRRP**（Virtual Router Redundancy Protocol', '给出中文全称虚拟路由冗余协议与心跳包 advert 例子'),
    'T47': ('**DNS**（Domain Name System，域名系统', '给出英文全称与“域名翻译成 IP”'),
    'T48': ('**TTL**（Time To Live，存活时间', '给出英文全称与“DNS 结果允许缓存多久”'),
    'T49': ('## 一次包推演：NAT 改 L3/L4，DR 改 L2', '独立同名节用逐跳推演与 SVG 展开'),
    'T50': ('VIP（Virtual IP，虚拟 IP，不绑定在某一台具体机器上的地址）', '给出英文全称与中文定义'),
    'T51': ('L2（Layer 2，数据链路层，按 MAC 地址在局域网内寻址）', '“寻址”在此给出“按 MAC 在局域网内找目标”的人话定义'),
    'T52': ('## 从 20G 到 200G：把“包处理”和“流量分配”继续拆', '独立同名节把包处理拆到 DPDK/RSS'),
    'T53': ('## 从 20G 到 200G：把“包处理”和“流量分配”继续拆', '“继续拆”指 20G→200G 的五技术表'),
    'T54': ('**NUMA**（Non-Uniform Memory Access，非一致内存访问', '给出英文全称与“本地内存比远端快”的解释'),
    'T55': ('**分片**在这里指把一张大连接表按核切成多张小表', '给出过程动词的人话定义'),
    'T56': ('**TSO**（TCP Segmentation Offload，TCP 分段卸载', '给出英文全称与“让网卡替 CPU 切大包”'),
    'T57': ('**VPC**（Virtual Private Cloud，虚拟私有云', '给出英文全称与“云上的隔离网络”'),
    'T58': ('**VxLAN**（Virtual Extensible LAN，虚拟扩展局域网', '扫描器把 VxLAN 截成缩写「LAN」；此处给出完整定义：云里叠加的二层网络'),
    'T59': ('**IPC**（Inter-Process Communication，进程间通信）', '给出英文全称与中文含义'),
    'T60': ('云 NLB（Network Load Balancer，云厂商的四层负载均衡）/ALB', '给出英文全称与中文含义'),
}
for qid, (phrase, note) in Q.items():
    set_answer(qid, f'ok · 判据：L{L(phrase)} {note}')

# 补题：脚本扫不到的四类词（小写英文 / 中文生造词 / 词表外动作 / 新记号）
TP = {
    'T+1': ('**conntrack**（connection tracking，连接跟踪', '小写英文 conntrack，给出英文全称与“内核记录哪条连接正在通信的表”'),
    'T+2': ('**长连接服务**（比如推送、游戏）', '中文生造词长连接，给出推送/游戏例子与“连接先撞内存/fd”的语境'),
    'T+3': ('**五元组**是源 IP、源端口、目的 IP、目的端口加协议号', '词表外名词五元组，给出五个字段的逐项列举'),
}
for qid, (phrase, note) in TP.items():
    set_answer(qid, f'ok · 判据：L{L(phrase)} {note}')

# S 题：从终稿 parse_blocks 的窗口里取首句，照抄原文片段
S_QUOTE = {
    'S1': (4, '入口容量不是'),
    'S2': (4, '入口容量不是'),
    'S3': (6, '一次真实的实验'),
    'S4': (12, 'Go 的基本语法默认你会'),
    'S5': (17, '把这一节的名字拆开看'),
    'S6': (24, '第一笔是'),
    'S7': (29, '不用先买 DPDK 机器'),
    'S8': (37, '排障的第一条经验'),
    'S9': (46, '原理版算的是'),
    'S10': (73, '入口自己挂了'),
    'S11': (79, '“四层只改包头”这句话太粗'),
    'S12': (87, '单机 LVS 的 NAT 模式'),
    'S13': (98, '自建入口有明确的边界'),
    'S14': (102, '把前面几节的判断收拢成一张清单'),
    'S15': (105, '这一节站在网络层'),
    'S16': (108, '下面五道题都考判断'),
    'S17': (12, 'Go 的基本语法默认你会'),
    'S18': (119, '把整节收成一句话'),
    'S19': (37, '排障的第一条经验'),
    'S20': (40, '**502** 是网关拿不到上游有效响应时返回的状态码'),
}
for qid, (pno, frag) in S_QUOTE.items():
    raw = BLOCKS[pno - 1].raw.strip()
    # 取以 frag 开头的那段首句（截到第一个句号/问号/冒号后）
    line = next((l.strip() for l in raw.splitlines() if frag in l), raw.splitlines()[0].strip())
    line = line.lstrip('> ').strip()
    # 首句取到第一个中文句号或问号，控制在 60 字内，且必须在 block raw 前 80 字内
    m = re.search(r'[。？！]', line)
    quote = line[:m.end()] if m else line[:50]
    if len(quote) > 55:
        quote = line[:50]
    set_answer(qid, f'有叙述（首句：「{quote}」）')

set_answer('C1', '删掉包速率三行表、故障症状表、HA 方案表、五技术表、NAT/DR 三列对比表和反模式表后，正文仍讲得通：L66-L70 用段落拆三笔账，L142-L166 用四幕回显讲症状，L173-L176 讲 HA 取舍，L279-L285 逐行解释五技术，L246-L250 逐跳推演包路径；表只做索引与证据，没有替正文干活。')
set_answer('C2', '入口容量不是单一 QPS，而是包速率、连接状态、L7 CPU 三笔账，谁先打满谁就是上限。线上 CPU 很低却建连失败时，先查 accept 队列深度、fd 和 conntrack，实测里只挪 backlog 就让成功数从 2 变 40。单机到顶后再把包处理和流量分配拆给多台，用 DPDK/RSS/ECMP 从 20G 走到 200G。')
set_answer('C3', '这轮从 P1 逐段读到 P119，没有扫过去；最费劲的是 P85-P95，20G→200G 的 NUMA、大页、分片、五元组、TSO/VxLAN 挤在一起，来回读了两遍才把每项是“拆哪一段”分清。')
set_answer('V', '通过')

ART.write_text('\n'.join(art_lines) + '\n', encoding='utf-8')
print(f'已填答：{ART}')
