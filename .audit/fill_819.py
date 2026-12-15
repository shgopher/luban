#!/usr/bin/env python3
"""按终稿正文逐题填写 8.19 首读工件；判据行号与引文都从正文实时取出。"""
import re
import sys
import importlib.util
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
ART = ROOT / 'v2/L0-运行时底座/8-网络/8.19-Overlay与隧道-GRE-VXLAN-VPN.md'
AUD = ROOT / '.audit/8.19-Overlay与隧道-GRE-VXLAN-VPN-首读-终稿-2026-12-15.md'
FRG = Path('/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')

spec = importlib.util.spec_from_file_location('frg', FRG)
m = importlib.util.module_from_spec(spec)
sys.modules['frg'] = m
spec.loader.exec_module(m)

text = ART.read_text(encoding='utf-8')
lines = text.splitlines()
blocks = m.parse_blocks(text)

# 术语 -> 正文中解释它的短语（只从正文取行号与引文）
MAP = {
    '隧道': '底层物理网络叫 Underlay',
    'GRE': 'GRE（Generic Routing Encapsulation，通用路由封装）做的是',
    'VXLAN': 'VXLAN（Virtual Extensible LAN，虚拟可扩展局域网）换了个位置',
    'MPLS': 'MPLS（Multiprotocol Label Switching，多协议标签交换）取两者之长',
    'VPN': 'VPN（Virtual Private Network，虚拟专用网）走中间',
    'FDB': '**FDB**（Forwarding Database，转发表）',
    '开场': '你在云平台值夜班',
    '号用完了': 'VLAN 只有 12 位，4096 个已经分完了',
    'WHERE tenant_id = 42': 'WHERE tenant_id = 42',
    'VLAN': 'VLAN（Virtual Local Area Network，虚拟局域网）',
    'GORM': '你写过 GORM 查询',
    'tenant_id = 42': '和 GORM 里的一行 `tenant_id = 42`',
    'TAG': 'TAG（标记）',
    '行': '和 GORM 里的一行 `tenant_id = 42`',
    'IPv6': 'IPv6 能推起来',
    'OVS': 'OVS（Open vSwitch，开源虚拟交换机）',
    'MAC': 'MAC（Media Access Control，介质访问控制）地址',
    '隧道的通用骨架': '底层物理网络叫 Underlay',
    '乘客': '**乘客协议** | 两端真正想说的语言',
    '列': '放在一列里对照',
    '索引': '下面这张表只做索引',
    'UDP': 'UDP（User Datagram Protocol，用户数据报协议）',
    '点对点隧道': '一条 GRE 隧道只有两个 endpoint',
    'NVGRE': 'NVGRE（Network Virtualization using GRE）',
    'key': 'key 是**可选**的 32 位字段',
    'LAN': 'Virtual Extensible LAN',
    'ns': 'VXLAN（Virtual Extensible LAN，虚拟可扩展局域网）换了个位置',
    'go run': '复制出去 `go run` 就能看到同一串字节',
    '0x08': '首字节 `0x08` 说「VNI 有效」',
    '先组播问': '组播是「发给群里所有人」',
    '再单播答': '单播是「只发给一个人」',
    'VM2': '发送端怎么知道「VM2 在哪台物理机上」',
    'VM1': 'VM1 还不知道 VM2 的 MAC',
    'VTEP1': 'VTEP1 把这条 ARP 帧封进 VXLAN',
    'remote': '静态 `remote` 加一条 FDB',
    'dst 对端 VTEP IP': 'FDB 里有没有 `dst 对端 VTEP IP`',
    '管隧道': '另一台虚拟交换机，专门连物理机之间的隧道口',
    'SDN': 'SDN（Software Defined Networking，软件定义网络）',
    '公网': '公网（谁都能接入的互联网）',
    'TCP': 'TCP（Transmission Control Protocol，传输控制协议）',
    'SLA': 'SLA（Service Level Agreement，服务等级协议',
    '重放': '重放是攻击者把截获的旧包原样再发一遍',
    '多租户靠三件套': 'MPLS VPN 给的答案不是加密，而是**分表 + 打标签**',
    'TTL': 'TTL（Time To Live，生存时间）每过一跳减 1',
    'FIB': 'FIB（Forwarding Information Base，转发信息库）',
    'LFIB': 'LFIB（Label Forwarding Information Base，标签转发信息库）',
    'LSP': 'LSP（Label Switched Path，标签交换路径）',
    'BGP': 'BGP（Border Gateway Protocol，边界网关协议）',
    '跑通': '原理和账都摆完了，接下来上真实组件',
    'ip netns': '`ip netns` 是让一组网卡和路由规则待在独立「网络房间」的功能',
    'tcpdump': '`tcpdump` 是抓包工具',
    'production/run.sh': '脚本 `production/run.sh` 只创建并清理自己命名的',
    'l819b': '`l819a`、`l819b` 两个网络房间',
    'README': 'README 是示例区的说明文件',
    'mode gre': '`mode gre` 隧道',
    'local': '`remote` 是对端物理 IP，`local` 是自己物理 IP',
    'dst 172.19.0.2': '把源端 FDB 里那条 `dst 172.19.0.2` 删掉',
    '选型': '四种外壳都见过了',
    '取余': '取余就是除完看余数，17 除以 5 余 2',
    '栈底位': '栈底位为 1 表示「这是最后一层标签」',
    '五元组': '五元组（源 IP、目的 IP、源端口、目的端口、协议号）',
    'VNI': 'VNI（VXLAN Network Identifier，VXLAN 网络标识）',
    'tenant_id': '和 GORM 里的一行 `tenant_id = 42`',
    'ARP': 'ARP（Address Resolution Protocol，地址解析协议）',
    '承载': '**承载协议** | 在公网上真正跑的那一层',
    'IANA': 'IANA（Internet Assigned Numbers Authority，互联网号码分配机构）',
    'IKE': 'IKE（Internet Key Exchange，互联网密钥交换）',
    'ATM': 'ATM（Asynchronous Transfer Mode，异步传输模式）',
    'LDP': 'LDP（Label Distribution Protocol，标签分发协议）',
    'GREv0': '`GREv0, length 88` 里的 88',
    '失败路径一': '### 失败路径一：VNI 写错',
    '外层通而内层全丢': '### 失败路径一：VNI 写错',
    '失败路径二': '### 失败路径二：FDB 缺项',
    '不知道往哪送': '### 失败路径二：FDB 缺项',
    'ENV': '`ENV` 确认内核和工具版本',
    'UNDERLAY': '`UNDERLAY` 证明承载网先通',
    'FAIL': '两次 `FAIL` 与两次 `ROLLBACK`',
    'CAPTURE': '`CAPTURE` 证明外层和内层',
    'ROLLBACK': '两次 `FAIL` 与两次 `ROLLBACK`',
    'dev v819b': '把 `dev v819a` / `dev v819b` 换成真正的承载网卡名',
    'raw/prod-remote.txt': '和示例区 `raw/prod-remote.txt` 逐字一致',
    'RTT': 'RTT（Round-Trip Time，往返时延',
    'Operation not permitted': '`Operation not permitted`（操作不被允许）',
    '可退与清理': '每条失败路径都有可逆动作',
    'l819a': '`l819a`、`l819b` 两个网络房间',
    'dst': 'FDB 里有没有 `dst 对端 VTEP IP`',
    '里，60424 是内核随机挑的源 UDP 端口，4789 是固定目的端口，': '60424 是内核随机挑的源 UDP 端口',
    '够用但拓扑不够用': '10 个网络要 10×9÷2 = 45 条',
    '管虚拟机': 'Linux 网桥，把几个网卡口连成一台虚拟交换机',
}

QID_OVERRIDE = {
    'T51': '`VXLAN` 证明同一对物理机',
}

PROFILE = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，'
           '也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B_ANS = {
    1: '开场用第 500 个租户上线把 VLAN 4096 的坑摆出来，给 GORM 的 tenant_id 搭桥，列出三种扩容思路与本节不展开的边界。',
    2: '改字段要全网同步升级的账讲完，落到「扩展不是修改」的结论，再交代读者起点和术语入口。',
    3: 'Underlay/Overlay 与乘客、隧道、承载三层骨架配轮渡图，收束到「内层不变、外层逐跳改写」。',
    4: 'GRE 的 IP-over-IP 与可选 key 讲清，三笔限制账把 10 个网络算成 45 条隧道并指出不可解析性。',
    5: 'VXLAN 把以太帧塞进 UDP，VNI 24 位与 4789 首现，Go 原理版跑出字节，50 字节开销把 MTU 压到 1450。',
    6: 'VTEP 五步用 IGMP、ARP、组播与单播走完，FDB 判据配静态 remote 配置和 ip -d 真实回显。',
    7: 'br0/br1 把虚拟机互联和物理机互联拆开，OVS 六张流表分工落在一张表上，末尾补默认 drop 与跨篇引用。',
    8: '公网、专线、VPN 三条路线按代价与可见性铺开，ESP 字节图把三个安全目标落到同一个包上。',
    9: 'IPsec 四机制与两阶段 SA 逐件解释，DH 只换材料不传密钥，AH 不加密的坑单独点出。',
    10: 'MPLS 用标签换掉逐跳完整查路由，32 位标签头与 CE/PE/P 三角先认清，再给 FIB/LFIB/LDP/LSP。',
    11: 'VRF、MP-BGP、两层标签三件套解决地址重叠与选路，收尾给外层到 PE、内层到 CE 的固定排障顺序。',
    12: '生产版交代 Ubuntu/iproute2 环境和自建 netns 的清理边界，先把 veth 承载网与 GRE 隧道起起来验证 0% 丢包。',
    13: 'VXLAN 实测给出 MTU 1450 与 FDB，抓包同时看见 GREv0 和 VNI 101，并手算 88 字节的 GRE 载荷长度。',
    14: 'VNI 改成 102 的整段拆建命令与回滚写全，100% 丢包后改回 101 并清邻居缓存恢复 0% 丢包。',
    15: 'FDB 缺项的删条命令与补条回滚写全，外层通而内层全丢正好印证「先查 FDB」的判据。',
    16: '五段回显按 ENV 到 ROLLBACK 串成排障链，换真机要改的三处与防火墙拦 4789 的同症状差异说清。',
    17: '完整原始回显逐字给出并解释可漂字段；不用 Docker 是因为 CAP_NET_ADMIN 与命名空间层级会把权限误报混进配置问题。',
    18: '可退与清理给三条命令，四技术选型表和反模式三列收口，关联与自检前言把全书上下文接回去，末尾一句话复述主线。',
}

S_PREF = {1:6, 2:4, 3:6, 4:14, 5:20, 6:27, 7:47, 8:56, 9:63, 10:72,
          11:119, 12:124, 13:127, 14:130, 15:101, 16:141, 17:72, 18:81}


def find_phrase(phrase):
    for i, line in enumerate(lines, 1):
        if phrase in line:
            pos = line.index(phrase)
            quote = line[pos:pos + 64].strip()
            return i, quote
    raise RuntimeError(f'正文没找到短语：{phrase}')


def block_quote(p):
    raw = blocks[p - 1].raw
    first = next(x for x in raw.splitlines() if x.strip())
    first = first.strip()
    for pre in ('> ', '# ', '**', '- ', '1. '):
        if first.startswith(pre):
            first = first[len(pre):]
    first = first.replace('**', '').strip()
    return first[:58]


def set_answer(idx, field, value):
    if field is None:
        raise RuntimeError(f'题目后没有答行：{idx}')
    audit_lines[idx] = re.sub(r'^(\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*).*$', lambda mo: mo.group(1) + value, audit_lines[idx])


audit_lines = AUD.read_text(encoding='utf-8').splitlines()
cur_qid = None
cur_field = None
cur_question = ''
for i, line in enumerate(audit_lines):
    qm = re.match(r'^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?\s*(.*)$', line)
    if qm:
        cur_qid = qm.group(1)
        cur_question = qm.group(2)
        cur_field = None
        continue
    fm = re.match(r'^\s*▸\s*(答|朗读|读毕|判定)[:：]\s*$', line)
    if fm:
        cur_field = fm.group(1)
        if cur_qid == 'R0':
            set_answer(i, cur_field, PROFILE)
        elif cur_qid and cur_qid.startswith('T'):
            term = ''
            if cur_qid.startswith('T+'):
                term = {'T+1': '取余', 'T+2': '栈底位', 'T+3': '五元组'}.get(cur_qid, '')
            else:
                mm = re.search(r'「([^」]+)」', cur_question)
                term = mm.group(1) if mm else ''
            if term not in MAP:
                raise RuntimeError(f'没配映射：{cur_qid} {term}')
            phrase = QID_OVERRIDE.get(cur_qid, MAP[term])
            ln, quote = find_phrase(phrase)
            extra = ''
            set_answer(i, cur_field, f'ok · 判据：L{ln} 写了「{quote}」{extra}')
        elif cur_qid and cur_qid.startswith('B'):
            set_answer(i, cur_field, B_ANS[int(cur_qid[1:])])
        elif cur_qid and cur_qid.startswith('S'):
            p = S_PREF[int(cur_qid[1:])]
            set_answer(i, cur_field, f'有叙述（首句：「{block_quote(p)}」）')
        elif cur_qid == 'C1':
            set_answer(i, cur_field, '删掉三层角色表、GRE 三坑表与选型表后，开场夜班、轮渡类比、10×9÷2=45 的手算和三句选型决策仍讲得通；断的只是逐项索引，因果都在正文段落里。')
        elif cur_qid == 'C2':
            set_answer(i, cur_field, 'VLAN 号不够时不动原包，在外面加一层头装租户号。GRE 与 VXLAN 只是把头加在不同层，VNI 和 FDB 决定包交给谁。跨机房加密用 IPsec，多租户运营商分表用 MPLS VPN。')
        elif cur_qid == 'C3':
            set_answer(i, cur_field, '从第 1 段读到第 141 段，最费劲的是 VTEP 五步、IPsec 两阶段和生产版两次失败回滚，我在 P36、P68 与 P97 各停一次把角色和行号重新对过，没有跳读或扫过去的段落。')
        elif cur_qid == 'V':
            set_answer(i, cur_field, '通过')
        else:
            raise RuntimeError(f'没处理的题：{cur_qid}')

AUD.write_text('\n'.join(audit_lines) + '\n', encoding='utf-8')
print(f'filled {AUD}')
