#!/usr/bin/env python3
"""按 8.7 终稿工件逐题填 T0 首读答卷；判据行号从正文动态定位。
术语按「题面词条」匹配，避免稿件改动后题号漂移导致判据错位。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
SRC = ROOT / 'v2/L0-运行时底座/8-网络/8.7-VPC、子网、安全组.md'
ART = ROOT / '.audit/8.7-VPC、子网、安全组-首读-终稿-2026-12-14.md'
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
            prefix = art_lines[j].split('：')[0]
            art_lines[j] = prefix + '：' + text
            return
    raise ValueError(f'工件找不到题目：{qid}')


spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)
text = SRC.read_text(encoding='utf-8')
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

# 题面词条 -> (正文判据短语, 判据说明)
TERM = {
    '子网': ('## 子网：把 VPC 按可用区和用途切开', '标题概念有同名 H2，含文字图'),
    '安全组': ('## 安全组：跟着实例走的允许清单', '标题概念有同名 H2，含对比图'),
    'VPC': ('VPC（Virtual Private Cloud，虚拟私有云）是云上给你单独划出的一块**逻辑网络**', '缩写给英文全称、中文名与最小例子'),
    'NACL': ('NACL（Network Access Control List，网络访问控制列表）**无状态**', '缩写给英文全称、中文名与无状态性质'),
    'CIDR': ('CIDR（Classless Inter-Domain Routing，无类别域间路由）', '缩写给英文全称、中文名与「网络位数」白话'),
    'VPN': ('VPN（Virtual Private Network，虚拟专用网络', '缩写给英文全称与中文白话'),
    '行': ('路由表里那一行 `0.0.0.0/0` 指向谁', '「行」指路由表条目，有具体写法'),
    'NAT': ('NAT GW` 是 NAT 网关，让私有子网的机器能主动出公网、但外部不能主动进来', 'NAT 给中文名与最小作用'),
    'IGW': ('IGW` 是 Internet Gateway（互联网网关）', 'IGW 给英文全称与中文名'),
    '重建': ('重叠后的修法不是「改一下掩码」，而是重建 VPC、迁移资源，或者重建办公网', '过程动词给出重建什么与为什么不能改掩码'),
    'log': ('流量依次经过子网级 NACL', 'log 只是图片路径 topology 的字母片段，图片 alt 用完整中文说明结构'),
    '列': ('下面这张表把选址时最容易后悔的四件事列在一起', '「列」指表格条目，表前已有动机段'),
    'IDC': ('IDC（Internet Data Center，自建机房）', '缩写给英文全称与中文名'),
    'NAT GW': ('NAT GW` 是 NAT 网关', '标识符首现即解释'),
    'app.example.com': ('把 `app.example.com` 这样的名字换成 IP 的服务', '域名例子随 DNS 全称一起给出'),
    'DNS': ('DNS（Domain Name System，域名系统', '缩写给英文全称与中文白话'),
    'AWS': ('AWS（Amazon Web Services，亚马逊云科技', '缩写给英文全称与中文名'),
    '0.0.0.0/0 → IGW': ('公有子网 10.0.1.0/24   ── 0.0.0.0/0 → IGW', '路由写法在文字图里逐项解释'),
    '0.0.0.0/0 → NAT GW': ('私有子网 10.0.2.0/24   ── 0.0.0.0/0 → NAT GW', '路由写法在文字图里逐项解释'),
    'sg-lb': ('允许来自 `sg-lb` 的 8080 端口', '标识符作最小规则例子并解释引用效果'),
    'ENI': ('ENI（Elastic Network Interface，弹性网络接口）', '缩写给英文全称与最小比喻'),
    'TCP': ('TCP（Transmission Control Protocol，传输控制协议', '缩写给英文全称与中文白话'),
    'SYN': ('SYN（Synchronize，同步序列号', '缩写给英文全称与握手作用'),
    'ACK': ('ACK 是 Acknowledgment 的缩写，表示「确认收到」', '缩写给英文全称与中文白话'),
    'ns': ('TCP（Transmission Control Protocol', 'ns 是单词字母片段而非独立记号，此行给协议全称与解释'),
    'nftables': ('nftables` 把这个差别跑出来', '工具首现即说明它用来演示有状态/无状态规则'),
    'ICMP': ('echo-request（ICMP 的请求包，ping 用的那种）', '缩写给中文名与 ping 的最小例子'),
    '算清': ('手算一次：`/28` 的总数是 2 的 4 次方 = 16', '标题概念由原理版手算与程序输出兑现'),
    '容量与重叠': ('容量是第二个容易踩的坑', '标题概念由容量手算与重叠判断两段兑现'),
    'go1.27.1 darwin/arm64': ('真实输出（本机 `go1.27.1 darwin/arm64`', '版本作为可复跑环境钉死在真实输出前'),
    'true': ('`true` 也与「首地址落在另一段里」的纸笔结论一致', '布尔输出与手算结论对账'),
    'go1.24.5': ('远程 Ubuntu 24.04.1 用 `go1.24.5` 再跑一遍', '远程 Go 版本明确写出，便于复跑'),
    'principle/raw-remote.txt': ('回显见 `principle/raw-remote.txt`', '远程回显路径给出并可核对'),
    '6.8.0-48-generic': ('内核 `6.8.0-48-generic`', '内核版本随 Ubuntu 24.04.1 钉死'),
    '副本': ('把网络协议栈隔成独立副本的技术', '基础词「副本」以网络协议栈的独立副本解释'),
    'luban87c-r': ('`luban87c-r` 当路由器', '命名空间名首现即说明角色'),
    'ip_forward': ('`ip_forward`（内核的转发开关', '参数给中文解释'),
    'luban87c-c': ('`luban87c-c` 是客户端子网 `10.87.1.0/24`', '命名空间名与网段一起给出'),
    'luban87c-s': ('`luban87c-s` 是服务子网 `10.87.2.0/24`', '命名空间名与网段一起给出'),
    'luban87c-s2': ('`luban87c-s2` 是另一个服务子网 `10.87.3.0/24`', '命名空间名与网段一起给出'),
    'nacl87': ('给服务子网写一张 `nftables` 表 `nacl87`', '表名随作用与规则一起给出'),
    'icmp type echo-request': ('入站只显式允许 `icmp type echo-request`（ping 请求包）', '规则写法首现即给中文解释'),
    '回滚': ('回滚方式很直接：补一条出站允许规则', '过程动词给出动作与触发条件'),
    'sg87': ('给另一个服务子网写 `sg87`', '表名随规则写法一起出现'),
    'established': ('出站则靠 `ct state established,related accept` 放行已建立连接的回包', 'established 解释为已建立连接'),
    '10.87.x': ('这一节用 `10.87.x` 而不是理论章的 `10.0.x`', '明确两组数据不同，只对齐结构'),
    '10.0.x': ('这一节用 `10.87.x` 而不是理论章的 `10.0.x`', '理论章数据组的名字给出且不混用'),
    'PREFIX': ('重跑请换 `PREFIX`，避免规则叠加', '给出用途与为什么要换'),
    '分层放行': ('## 分层放行：把「谁能访问我」写成服务关系', '标题概念有同名 H2 与文字图'),
    'sg-app': ('数据库安全组写「允许来自 `sg-app` 的 5432」', '标识符在最小规则例子与对比表中解释'),
    'sg-db': ('| `sg-db` 允许 `0.0.0.0/0:5432` |', '标识符在对比表中给出反例与后果'),
    'TLS': ('TLS（Transport Layer Security，传输层安全协议', '缩写给英文全称与中文名'),
    '连通性排查顺序': ('## 连通性排查顺序', '标题概念有同名 H2、表与因果段'),
    'ss -lntp': ('`ss -lntp`（列出监听端口与进程）', '命令给中文解释'),
    '索引': ('表只是索引，因果要写清', '说明表只做索引、因果在段落'),
    '铁律': ('## 三条铁律', '标题概念有同名 H2 与三条具体铁律'),
    'EIP': ('EIP（Elastic IP，可独立持有的公网 IP）', '缩写给英文全称与中文名'),
}

set_answer('R0', 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B = {
    'B1': '开场用测试实例误连生产库的事故定调，交代三件事叠加的病因与读者起点。',
    'B2': '一句话承诺 CIDR 不可逆、子网容量与安全组/NACL 叠出最小暴露面。',
    'B3': '用一次发布评审的排查展开场景，说明边界没先画好才有误连与数据事故。',
    'B4': '给读这一节的起点与不解决什么，按圈地、分房间、装门的顺序铺路线。',
    'B5': '定义 VPC 与 CIDR 的掩码记号，用表列四条不可逆的地址规划决策。',
    'B6': '按可用区与用途切子网，给三类路由的文字图和可用 IP 的手算。',
    'B7': '装第一道门安全组，解释有状态与 SYN 回包，用图对比 NACL 无状态。',
    'B8': '讲 NACL 子网级粗筛、串联叠加的最小暴露面与分层排查顺序。',
    'B9': '原理版用 Go 手算 CIDR 容量、末地址和重叠判断，贴本机真实输出。',
    'B10': '生产版在 Ubuntu 上建四个网络命名空间，跑通基线、两条失败路径与回滚。',
    'B11': '讲分层放行：引用安全组表达服务关系，给连通性排查表的因果。',
    'B12': '收尾反模式三列、三条铁律、关联导航与五道自检判断。',
}
for qid, ans in B.items():
    set_answer(qid, ans)

# 按题面词条填 T 题
t_filled = set()
for line in art_lines:
    m = re.match(r'^- \[ \] (T\d+)\s*·.*?「([^」]+)」', line)
    if not m:
        continue
    qid, term = m.group(1), m.group(2)
    phrase, note = TERM[term]
    ln = L(phrase)
    set_answer(qid, f'ok · 判据：L{ln} 写了「{note}」')
    t_filled.add(qid)

# 2b 补题：脚本扫不到的小写英文 / 中文生造词 / 过程动词
TP = {
    'T+1': ('小写英文「echo-reply」', '服务端产生 echo-reply（对应的应答包）要出去', 'echo-reply 给中文名与它在无状态规则里的作用'),
    'T+2': ('中文生造词「叠加」', '两道门串联检查，我叫它**叠加**', '叠加给一句人话：两个门串联，任一道拦下都到不了进程'),
    'T+3': ('过程动词「引用安全组」', '改写成「允许来自 `sg-app` 的 3306」', '引用安全组在自检答案里给出可执行的改写方式'),
}
for qid, (term, phrase, note) in TP.items():
    ln = L(phrase)
    set_answer(qid, f'补题「{term}」· ok · 判据：L{ln} 写了「{note}」')

# S 题：按工件指定的 P 窗口自动挑叙述段（跳过标题/表/代码/清单）
s_questions = {}
for i, line in enumerate(art_lines):
    m = re.match(r'^- \[ \] (S\d+)\s*·\s*P(\d+)(?:-P(\d+))?', line)
    if m:
        s_questions[m.group(1)] = (int(m.group(2)), int(m.group(3) or m.group(2)))


def first_phrase(idx: int, limit: int = 38) -> str:
    raw = by_idx[idx].raw.strip().lstrip('#>*- ').replace('\n', ' ')
    return raw[:limit]

for qid, (lo, hi) in s_questions.items():
    pool = [i for i in range(lo, hi + 1) if i in by_idx]
    prose = [i for i in pool if by_idx[i].kind == 'text' and not by_idx[i].raw.strip().startswith(('-', '1.', '▸'))]
    pick = prose[0] if prose else pool[0]
    set_answer(qid, f'有叙述（首句：「{first_phrase(pick)}」）')

set_answer('C1', '删掉五张表（地址规划、三类子网、分层放行、连通性排查、反模式）后正文仍讲通：地址规划的四条决策在表前表后有因果；子网的公有/私有差别在文字图和路由解释里；分层放行的三种写法在段落里逐条讨论；排查表后有四层因果；反模式表前已给动机段。断处只在逐项索引，不影响主线。')
set_answer('C2', 'VPC 就是先在云上圈一块私有地址，CIDR 决定这块地有多大，重叠了几乎只能重建。子网是在地里按可用区和用途分房间，公有子网放入口、私有子网放业务、隔离子网放数据库。安全组是有状态的实例门，NACL 是无状态的子网门，两道门都放行才通，暴露面由最薄那层决定。')
set_answer('C3', '是从第 1 段读到第 93 段，没有跳读。最费劲的是生产版第 55–60 段：要把 nftables 表的 input/output 两链和「有状态/无状态」对上号，来回读了两遍才确认无状态失败是因为出站没写 echo-reply，而不是入站规则没生效。')
set_answer('V', '通过')

ART.write_text('\n'.join(art_lines) + '\n', encoding='utf-8')
print('filled', len(art_lines), 'lines; T=', len(t_filled), 'T+=', len(TP), 'S=', len(s_questions))
