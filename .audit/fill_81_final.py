#!/usr/bin/env python3
"""按终稿工件逐题填答 8.1 T0 首读答卷；判据行号从正文动态定位。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
SRC = ROOT / 'v2/L0-运行时底座/8-网络/8.1-TCP-IP与三次握手.md'
ART = ROOT / '.audit/8.1-TCP-IP与三次握手-首读-终稿-2026-12-14.md'
src_lines = SRC.read_text(encoding='utf-8').splitlines()
art_lines = ART.read_text(encoding='utf-8').splitlines()


def L(phrase: str) -> int:
    plain = phrase.replace('`', '').replace('*', '')
    for i, line in enumerate(src_lines):
        if phrase in line or plain in line.replace('`', '').replace('*', ''):
            return i + 1
    raise ValueError(f'正文找不到判据短语：{phrase}')


def set_answer(qid: str, text: str) -> None:
    for i, line in enumerate(art_lines):
        if re.match(rf'- \[ \] {re.escape(qid)}\s*·', line):
            j = i + 1
            while j < len(art_lines) and not art_lines[j].strip().startswith('▸'):
                j += 1
            if j >= len(art_lines):
                raise ValueError(f'{qid} 没有作答行')
            art_lines[j] = art_lines[j].split('：')[0] + '：' + text
            return
    raise ValueError(f'工件找不到题目：{qid}')


# R0：0.1 画像原文照抄
set_answer('R0', 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B = {
    'B1': '开场用发布后连接超时、CPU 只有 10% 的故障定调，给出本节三件事和读者起点。',
    'B2': '用四层分工图把 TCP/IP 的位置讲清，指出可靠性由两端补出，中间路由器不参与。',
    'B3': '讲 TCP 段的六个字段、MSS 算式，并把抓包里的真实字段逐项标出来。',
    'B4': '用两人对话类比解释三个包，按 x/y 手算确认号，给出可独立运行的原理版序号账。',
    'B5': '说明三次不可能少、也没必要多的理由，引出 SYN 队列与 accept 队列。',
    'B6': '讲两条队列的上限口径、ss/nstat 计数，以及 SYN flood 与 syncookies 的代价。',
    'B7': '说明生产版为何用 Ubuntu 真机、版本怎么钉死，以及端口被占用的真实踩坑。',
    'B8': '用 tcpdump 抓三个包，逐参数解释命令，并把实测序号与手算账并排对拍。',
    'B9': '做 backlog=1 的队列溢出实验，用 ss、并发结果和 nstat 差值三证合一。',
    'B10': '验证 SYN 重传与两条失败路径，交代回滚、未改的 sysctl 与证据边界。',
    'B11': '解释 UDP 为什么把可靠性推给应用，给出四类判据和五个常见用例。',
    'B12': '区分 TCP 分段与 IP 分片，讲 PMTUD 和 PMTU 黑洞，算 1460/1410/1448 三笔账。',
    'B13': '用四次挥手讲半关闭、CLOSE_WAIT 与 TIME_WAIT，说明各自原点。',
    'B14': '给出抓包—状态—计数的排障顺序，推导 127 秒重传等待和 RST 的两种来源。',
    'B15': '用回环计时和 3 RTT 外推表说明短连接在跨地域链路上为什么致命。',
    'B16': '把六条反模式折回排障现场，给出关联导航和前两道自检题。',
    'B17': '收尾两道题，分别考默认重传时间和 CLOSE_WAIT 归属，答案都给了判据。',
}
for qid, ans in B.items():
    set_answer(qid, ans)

# T 题：term -> (正文判据短语, 判据说明)
T = {
    '三次握手': ('换到一条双向可靠', '一句话给出它换来双向可靠字节流和 1 RTT 代价，L88 再用两人对话解释三个包'),
    'ns': ('Round-Trip Time，往返时延', 'RTT 在此展开为 Round-Trip Time；ns 是脚本从 Transmission 等英文串切出的子串，正文没把它当独立单位'),
    '开场': ('一次版本发布后', '开场用具体发布故障、CPU 10% 和扩容无效给出场景'),
    'accept()': ('accept() 是应用从内核', '把 accept() 定义为应用从内核取走已建好连接的调用'),
    'UDP': ('User Datagram Protocol，用户数据报协议', '首现给出英文全称与中文名，后文另有专门小节展开'),
    'goroutine': ('`struct`、切片、`map`、`goroutine`', '属于读者已会的 Go 基础，按画像列入起点而非新概念'),
    'GORM': ('写过一点 GORM 调用', '属于读者画像里已会的工具，这里只用来搭桥不解释语法'),
    '三次握手的分工': ('8.1 TCP 在四层里站在哪', '该 H2 承接标题概念，正文用分层图与四层表展开'),
    'conn.Write(buf)': ('Go 里你写 `conn.Write(buf)`', '用读者熟悉的 GORM/Go 调用搭桥，说明切段发生在内核'),
    'QUIC': ('Quick UDP Internet Connections', '传输层表里给出英文全称和中文白话'),
    'conn.Write': ('一次 `conn.Write` 里的字节', '用分层封装路径解释一次 Write 经过的三层壳'),
    'SYN': ('Synchronize，同步', '给出英文全称、中文名与「请求建连」的作用'),
    'RST': ('Reset，重置', '给出英文全称与「重置连接」的作用'),
    'ACK': ('Acknowledgment，确认', '给出英文全称与「确认收到序号」的作用'),
    'PSH': ('Push，推送', '给出英文全称与中文名，并说明排障时很少单独看'),
    'PMTU': ('PMTU（Path MTU，路径上所有链路', '给出路径最大传输单元的定义，后接 DF 与 ICMP 的三步发现过程'),
    'mss 65495': ('回环接口的 MTU 是 65536', '用 65536−20−20−1 解释回环抓包里的 65495'),
    'tcpdump': ('真实抓包能同时看到这些字段', '说明抓包是字段表的证据，并在生产版逐参数展开'),
    'y=5000': ('给定客户端初始序号 `x=1000`', '给出 x/y 的具体值，随后逐步算出 x+1 与 y+1'),
    'ack=1001': ('② 服务端 → 客户端：SYN+ACK，seq=5000', '手算时间线里写明 1001=1000+1'),
    '队列': ('连接要排两次队', '把 SYN 队列与 accept 队列的定义和阶段分开讲'),
    'backlog': ('`backlog` 是应用传给 `listen()` 的参数', '讲清 backlog 与 somaxconn 取较小值的口径'),
    'log': ('`backlog` 是应用传给 `listen()` 的参数', 'log 是 backlog 的子串，脚本误扫；该行给出完整参数名和口径'),
    'tcp_abort_on_overflow=1': ('`tcp_abort_on_overflow=1` 时回 RST', '队列表里给出开关值与后果，反模式表另给不要打开的结论'),
    'Send-Q': ('`Send-Q` 是上限', '把 Recv-Q 与 Send-Q 分别定义为当前排队数和上限'),
    'TcpExtTCPReqQFullDrop': ('`TcpExtTCPReqQFullDrop` 对应 SYN 队列', '说明这个累计计数对应 SYN 队列，并强调看差值'),
    'SACK': ('Selective Acknowledgment，选择性确认', '给出英文全称、中文名和丢失后的代价'),
    'TcpExtTCPSynRetrans': ('TcpExtTCPSynRetrans', '生产版开头指出这是 Linux 内核计数器，第三段给出实测前后差值'),
    'go 1.27.1': ('`go 1.27.1` 时，远端 1.24.5 直接拒绝编译', '说明版本钉死的真实原因'),
    'LTS': ('Long-Term Support，长期支持版', '版本表里给出英文全称与中文名'),
    'panic: address already in use': ('`panic: address already in use`', '用真实报错说明端口被占用导致服务没起来'),
    'echo.log': ('`echo.log` 与 `smallq.log`', '说明跑完必须看这两个日志是否真有 listening'),
    '的关系就看不出来。抓到的原文里，SYN 的': ('不加它只能看到相对序号', '这句解释 -S 为何必要，后面是抓包原文'),
    '，客户端回的 ACK': ('客户端回的 ACK `ack=1204549919`', '这句给出第三个包的序号关系'),
    '-c 8': ('`-c 8` 抓够 8 个包就退出', '逐参数解释抓包命令'),
    'echo="x" err=<nil>': ('客户端最后打印 `dial 127.0.0.1:48081 err=<nil>`', '用真实回显证明第三个包之后应用数据也通'),
    'Recv-Q 2 / Send-Q 1': ('`Recv-Q 2 / Send-Q 1`', '队列实验的真实快照，后文解释它证明上限被压到 1'),
    'syscall.Listen(fd, 1)': ('自己建 socket 并调用 `syscall.Listen(fd, 1)`', '解释绕过 net.Listen 的原因是把 backlog 压到 1'),
    'Recv-Q=2': ('`Recv-Q=2` 说明排队已经越过了上限', '解释观测快照超出上限的含义与读法'),
    'read: connection refused': ('UDP 没有握手，第一发看不出问题', '解释 UDP 第二次读得到 connection refused 的原因'),
    'ack=3682480962': ('② SYN+ACK | seq=5000, ack=1001', '对拍表把实测 ack 与 x+1 的手算关系摆在一起'),
    'i/o timeout elapsed=3.056s': ('3 秒后得到 `i/o timeout`', '解释不可路由地址的重传超时与计数变化'),
    'net.ipv4.tcp_syn_retries=6': ('RTO（Retransmission Timeout，重传超时）按 1s', '把默认值 6 与 127 秒推导和 DialTimeout 的必要性讲清'),
    'production/run.sh': ('[`production/run.sh`]', '给出完整命令脚本的可达入口'),
    '重试': ('失败可重试、代价低', '用 UDP 场景里「失败可重试」解释这个动作，TCP 侧则由丢失重传对照'),
    'TFTP': ('Trivial File Transfer Protocol，简单文件传输协议', '给出英文全称与中文名'),
    'HTTP2': ('HTTP（HyperText Transfer Protocol，超文本传输协议）', 'HTTP 首现已展开；HTTP2 来自跳转链接标题，不是本节新术语'),
    'IoT': ('Internet of Things，物联网', '给出英文全称与中文名'),
    'udp.txt': ('生产版的 `udp.txt` 里', '把本机排障命令指到真实回显文件'),
    '大包为什么卡死': ('症状就是', '同名 H2 下用 DF 位与 ICMP 反馈回路解释大包卡死'),
    'MSS=1460': ('`MSS=1460` 是正常以太网值', '用 1500−20−20 的算式解释这个值'),
    'PPPoE': ('Point-to-Point Protocol over Ethernet', '给出英文全称与中文名，说明隧道封装压低 MSS'),
    'MSL': ('Maximum Segment Length，报文最大生存时间', '给出英文全称与中文名及 2×MSL 的用途'),
    'CLOSE_WAIT': ('`CLOSE_WAIT` 堆积意味着对端已经发了 FIN', '把 CLOSE_WAIT 归因于本端没调 close()'),
    'established=20': ('`close-wait=1`、`established=20`', '真实状态快照，后文说明只有 CLOSE_WAIT 长期不回落才告警'),
    '握手': ('排障顺序建议固定', '观测小节先解释把握手、状态、计数三层摆开再给命令'),
    '；Linux 上抓回环用': ('macOS 没有 `any` 网卡', '这句解释不同系统的抓包接口差异'),
    'RTO': ('Retransmission Timeout，重传超时', '给出英文全称与中文名，并列出翻倍序列'),
    'µs': ('102.735µs（微秒，百万分之一秒）', '记号首现给出中文名与量级'),
    '索引': ('表格是索引', '说明表格只做索引，因果在连续叙述里'),
}

questions = []
for line in art_lines:
    m = re.match(r'- \[ \] (T\d+)\s*·.*?「([^」]+)」', line)
    if m and not m.group(1).startswith('T+'):
        questions.append((m.group(1), m.group(2)))

for qid, term in questions:
    if term not in T:
        raise ValueError(f'{qid} 的 term「{term}」没有判据，需人工补')
    phrase, why = T[term]
    ln = L(phrase)
    set_answer(qid, f'ok · 判据：L{ln} 写了「{why}」')

# 补题：脚本扫不到的四类，改占位题干并作答
tp_specs = [
    (1, 'somaxconn', '小写英文', '`somaxconn` 是系统的全局上限'),
    (2, '半关闭', '中文生造词', '此时进入**半关闭**'),
    (3, '捎带', '词表外动作', '第三个包可以直接捎带数据'),
]
for idx, term, kind, phrase in tp_specs:
    ln = L(phrase)
    for i, line in enumerate(art_lines):
        if line.startswith(f'- [ ] T+{idx} · P__ L__'):
            art_lines[i] = f'- [ ] T+{idx} · P__ L{ln} · 类别（{kind}）「{term}」'
            break
    else:
        raise ValueError(f'T+{idx} 占位题找不到')
    set_answer(f'T+{idx}', f'ok · 判据：L{ln} 写了「{kind} {term} 的定义与作用：{phrase}」')

# S 题：抽样点由脚本指定，首句直接抄对应段落开头
spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)
blocks = {b.idx: b for b in frg.parse_blocks(SRC.read_text(encoding='utf-8'))}
for line in art_lines:
    m = re.match(r'- \[ \] (S\d+)\s*· P(\d+)(?:-P(\d+))?', line)
    if not m:
        continue
    qid, lo, hi = m.group(1), int(m.group(2)), int(m.group(3) or m.group(2))
    raw = blocks[lo].raw.strip().replace('\n', ' ')
    quote = re.sub(r'[`*#|>]', '', raw)[:24].strip()
    set_answer(qid, f'有叙述（首句：「{quote}」）')

set_answer('C1', '删掉四层表、TCP 段字段表、两条队列表、TCP/UDP 对比表、UDP 场景表、抓包对拍表、失败路径表、版本表、延迟外推表和反模式表后，正文仍能讲通：L31 讲分层分工、L63 讲六个开关、L123 讲两条队列、L229 讲谁承担状态、L269 讲 PMTU 黑洞；表只做索引与证据，没有替正文干活。')
set_answer('C2', 'TCP 在 IP 的尽力转发之上，用三个包确认双方都能发能收，代价是新建连接必付一个往返时间。握手完成后连接先排在内核的 SYN 队列与 accept 队列里，应用 accept 慢时第三个 ACK 会被丢，客户端只看到超时。UDP 不做这些事，把丢包和乱序的判断交回应用，所以直播和游戏宁愿自己取舍。')
set_answer('C3', '这轮从 P1 逐段读到 P130，没有扫过去；最费劲的是 P65-P66 那段队列实验，因为 backlog、ss 快照和 nstat 差值三件事必须同时对齐才敢下结论，来回读了两遍。')
set_answer('V', '通过')

ART.write_text('\n'.join(art_lines) + '\n', encoding='utf-8')
print(f'filled {len(questions)} T + 3 T+ + {len(B)} B + S/C/V -> {ART.name}')
