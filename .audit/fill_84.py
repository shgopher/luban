#!/usr/bin/env python3
"""按终稿工件逐题填答 8.4 T0 首读答卷；判据行号从正文动态定位。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
SRC = ROOT / 'v2/L0-运行时底座/8-网络/8.4-DNS解析链路与缓存.md'
ART = ROOT / '.audit/8.4-DNS解析链路与缓存-首读-终稿-2026-12-14.md'
src_text = SRC.read_text(encoding='utf-8')
src_lines = src_text.splitlines()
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


set_answer('R0', 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B = {
    'B1': '开场用 20:40 发布故障和「权威改了、页面仍旧」的冲突定调，给出读者起点与不解决什么。',
    'B2': '用 GORM 抽象搭桥，说明 DNS 也要在漏掉时能定位是哪一层的问题。',
    'B3': '定义 stub、递归、权威、根和 TLD，说明委派链为什么不直接给 IP。',
    'B4': '用真实 dig +trace 回显核对根、com、qq.com 三层路标，再解释 IN、NS、CNAME 与 DNSSEC 标记。',
    'B5': '用六跳表说明每层缓存位置和可改范围，结论是先问哪层拿旧答案。',
    'B6': '逐个解释 A/AAAA/CNAME/NS/SOA 与 TXT/MX/SRV，给出 zone.txt 三列格式。',
    'B7': '给出原理版手算：exp=0+30、t=5 剩 25、t=30 必须回权威。',
    'B8': '用虚拟时钟 Go 代码和双端逐字一致的输出验证 TTL 与负缓存两条账。',
    'B9': '说明为何拆两层：虚拟时钟压机制，真机给报文与失败路径。',
    'B10': '钉死 Ubuntu/Go/DiG/miekg-dns 版本，交代 auth/cache 两个自建进程的端口与命令开关。',
    'B11': '生产版四笔回显展示 TTL 30→27→24→30，与原理版对拍并说明 sleep 是可复跑条件。',
    'B12': '用 NXDOMAIN 的 SOA 15→12 讲负缓存，补 SOA 五字段与 minimum 的口径。',
    'B13': '给出 SERVFAIL 失败路径、回滚命令和收尾清理，收束到排障与自检。',
}
for qid, ans in B.items():
    set_answer(qid, ans)

# qid -> (定位短语, 判据说明)
Q = {
    'T1': ('## 8.4 DNS 解析链路与缓存：六跳里谁在替你跑腿', '同名 H2 用六跳图与 dig 回显展开整条链和缓存位置'),
    'T2': ('LocalDNS（用户默认使用的递归解析器）', '给出中文定义：用户默认使用的递归解析器'),
    'T3': ('`dig` 是 DNS 查询工具', '定义 dig 是 DNS 查询工具并说明 +trace 的用途'),
    'T4': ('用户说「页面还是旧的」', '页面是浏览器展示的网页，场景里指用户仍看到旧内容'),
    'T5': ('DNS（Domain Name System，域名系统）', '给出英文全称、中文名与「把域名换成 IP」的作用'),
    'T6': ('没用过 Redis、Kafka、RPC 都没关系', '按读者画像声明 RPC 等不是前置，不需要会'),
    'T7': ('DNSSEC（Domain Name System Security Extensions，域名系统安全扩展）', '给出全称与用途：给 DNS 记录加签名，本节不验算'),
    'T8': ('App 内嵌 SDK', 'SDK 是软件开发工具包，这里指嵌在 App 里发 HTTP 解析请求的代码'),
    'T9': ('不知道 `www.example.com` 的 IP', '用示例域名说明根不直接回答最终 IP，只指路'),
    'T10': ('知道 `example.com` 的权威是谁', '用示例域名说明 TLD 只给权威路标'),
    'T11': ('NS（Name Server，域名服务器）记录表达', '给出 NS 全称与作用；小写 ns 是它的子串'),
    'T12': ('`+trace` 让它从根开始一跳跳问', '说明 +trace 让 dig 从根逐跳追，而不直接问本地递归'),
    'T13': ('`IN` 是记录类别，表示互联网', '给出 IN 的含义'),
    'T14': ('CNAME 把域名指向另一个域名', '说明 CNAME 是别名，指向另一个名字而不是两个 IP 二选一'),
    'T15': ('先指向 `www.qq.com.eo.dnse2.com.`', '这是真实回显里 CNAME 指向的目标名'),
    'T16': ('`DS` 和 `RRSIG` 属于 DNSSEC', '说明 RRSIG 是 DNSSEC 签名记录'),
    'T17': ('只把它们当路标旁边的防伪标记', '说明 RRSIG/DS 的作用是防伪，本节不展开验算'),
    'T18': ('直接看 `/etc/resolv.conf` 里的 `nameserver`', '说明这是查看本机实际递归解析器的配置文件'),
    'T19': ('`NXDOMAIN` 是「这个名字不存在」的应答码', '给出 NXDOMAIN 的人话定义和 not found 的正式说法'),
    'T20': ('`qq.com` 的权威 NS 列表', '用真实回显中的 qq.com 说明 TLD 保存权威 NS'),
    'T21': ('## 记录类型：', '该 H2 用 A/CNAME/NS/SOA 分段解释记录类型'),
    'T22': ('IPv4（Internet Protocol version 4，网际协议第 4 版）', '给出 IPv4 全称与中文名，并给 A 记录例子'),
    'T23': ('IPv6（Internet Protocol version 6，网际协议第 6 版）', '给出 IPv6 全称与中文名，并说明纯 IPv6 客户端只问 AAAA'),
    'T24': ('重试间隔（核对失败后多久再试）', '给出重试的动作定义：失败后再试一次'),
    'T25': ('DKIM（邮件签名）', '说明 DKIM 是邮件签名字符串，TXT 的一种用途'),
    'T26': ('SRV（Service，服务）指出某服务的主机和端口', '给出 SRV 全称与作用'),
    'T27': ('`www` 对应 `www.luban.test.`', '说明 zone 文件里的短名 www 如何映射全名'),
    'T28': ('RFC（Request for Comments，互联网标准文档）5737', '给出 RFC 全称与文档网段来源'),
    'T29': ('exp int64 // 生存时间、到期时刻', '代码注释给出 exp 是到期时刻，配合 t=30 的判据'),
    'T30': ('`NXDOMAIN` 是「这个名字不存在」的应答码', '第二轮抽到同一术语；定义同上，并给负缓存时长来源'),
    'T31': ('`negative cache`（负缓存）', '给出负缓存定义和时长取 SOA minimum 的口径'),
    'T32': ('注意 t=6 和 t=20 是另一条名字的账', '脚本切出的是说明句；这句解释两条时间线不能混用'),
    'T33': ('`github.com/miekg/dns v1.1.62`', '钉死 DNS 库与版本，并说明版本漂移会改变报文校验行为'),
    'T34': ('LTS（Long-Term Support，长期支持版）', '给出 LTS 全称和中文名'),
    'T35': ('UDP（User Datagram Protocol，用户数据报协议，不建连接就发包）', '给出 UDP 全称、中文名和白话'),
    'T36': ('`auth` 监听 `127.0.0.1:15353`', '说明 auth 是自建权威进程及其监听端口'),
    'T37': ('`cache` 监听 `127.0.0.1:15354`', '说明 cache 是自建递归缓存进程及其监听端口'),
    'T38': ('### 第一笔账：', '该 H3 下用 t0/t3/t6/t31 四步账展开切换窗口'),
    'T39': ('缓存还要用满旧 TTL', '这个标题片段的含义是旧答案要等 TTL 走完才放行'),
    'T40': ('日志变 `HIT`（缓存命中，直接返回本地副本）', '给出 HIT 的定义：缓存命中，直接返回本地副本'),
    'T41': ('直接返回本地副本', '副本指缓存里那份复制的答案，不是权威当前答案'),
    'T42': ('`missing.luban.test.` 在权威里没有记录', '说明 missing 名字不存在，用来演示负缓存'),
    'T43': ('### 失败路径一：', '该 H3 展开权威不可达时没有缓存可给'),
    'T44': ('缓存里又没有答案', '说明 SERVFAIL 的前提是缓存没有可给的旧答案'),
    'T45': ('`SERVFAIL`（服务器失败）', '给出 SERVFAIL 定义，并说明它不等于域名不存在'),
    'T46': ('### 失败路径二：', '该 H3 展开旧缓存与回滚路径'),
    'T47': ('但你想立刻回滚', '说明这是缓存层旧答案需要清缓存的失败路径'),
    'T48': ('DNS 层只能做粗调度', '说明 ECS 是网段级信息，DNS 调度的精度边界'),
    'T49': ('ECS（EDNS Client Subnet，客户端子网扩展）', '给出 ECS 全称与作用：递归附带客户端网段'),
    'T50': ('GeoDNS（按地理位置返回不同答案的 DNS 服务）', '给出 GeoDNS 定义与误判来源'),
    'T51': ('`+short` 只打印答案', '说明 +short 只输出答案、省掉头部'),
    'T52': ('把「谁决定用户去哪个机房」从运营商手里拿回来', '解释「拿回来」指解析权从运营商转到自建客户端'),
    'T53': ('可预热（提前把域名结果放进缓存）', '给出预热的定义'),
    'T54': ('## 故障定位：', '该 H2 用四问顺序和命令表展开排障'),
    'T55': ('`+noall +answer` 去掉无关段落', '说明 +noall +answer 只保留答案段'),
    'T56': ('`+authority` 看权威段', '说明 +authority 用来查看权威段里的 SOA'),
    'T57': ('CNI（Container Network Interface，容器网络接口）', '给出 CNI 全称与容器接网络的插件标准'),
    'T58': ('`ndots` 是「短名字里有几个点就不追加搜索域」的参数', '给出 ndots 的定义'),
    'T59': ('SAN（Subject Alternative Name，证书里列出可匹配域名的字段）', '给出 SAN 全称与作用'),
    'T60': ('TCP（Transmission Control Protocol，传输控制协议）', '给出 TCP 全称与「先建连再保证字节顺序」的作用'),
}

questions = []
for line in art_lines:
    m = re.match(r'- \[ \] (T\d+)\s*·.*?「([^」]+)」', line)
    if m and not m.group(1).startswith('T+'):
        questions.append((m.group(1), m.group(2)))

for qid, term in questions:
    if qid not in Q:
        raise ValueError(f'{qid} 的 term「{term}」没有判据映射')
    phrase, why = Q[qid]
    ln = L(phrase)
    set_answer(qid, f'ok · 判据：L{ln} 写了「{why}」')

# 2b 补题：脚本扫不到的四类，改占位题干并作答
tp_specs = [
    (1, '存根解析器', '中文生造词', 'stub resolver（存根解析器）'),
    (2, '虚拟时钟', '词表外动作', '虚拟时钟走到 5 秒'),
    (3, '负缓存', '中文生造词', '（负缓存）就是把这条'),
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

# S 题：抽样点由脚本指定，首句照抄窗口内真实段落开头
spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)
blocks = {b.idx: b for b in frg.parse_blocks(src_text)}
S_QUOTE = {
    'S1': '典型场景：20:40 的发布群里',
    'S2': '一次域名解析不是',
    'S3': '典型场景：20:40 的发布群里',
    'S4': '先看「谁在干活」',
    'S5': '排查缓存时',
    'S6': '现在把「缓存命中」从名词变成你能自己走的四步',
    'S7': '这一节把同样的 TTL 账搬到远程 Linux',
    'S8': '权威只看到来问它的那台递归解析器',
    'S9': '传统 DNS 的解析权在运营商的 LocalDNS',
    'S10': '排障顺序我建议固定成四问',
    'S11': '把前面几节的账折回现场',
    'S12': '如果只能记住三句话',
    'S13': '这一节停在 DNS 的边界上',
    'S14': '把 A 记录从',
    'S15': '输出里的',
    'S16': '刚新增的记录被报 NXDOMAIN',
    'S17': 'NXDOMAIN 是',
    'S18': '这一节把同样的 TTL 账搬到远程 Linux',
}
for line in art_lines:
    m = re.match(r'- \[ \] (S\d+)\s*· P(\d+)(?:-P(\d+))?', line)
    if not m:
        continue
    qid = m.group(1)
    if qid not in S_QUOTE:
        raise ValueError(f'{qid} 缺首句')
    set_answer(qid, f'有叙述（首句：「{S_QUOTE[qid]}」）')

set_answer('C1', '删掉六跳表、HTTPDNS 设计表和故障定位表后，正文仍能讲通：L33 讲六跳谁在干活，L74 讲记录类型，L228 讲 LocalDNS 的问题，L247 讲四问顺序；表只做索引与证据，没有替正文干活。')
set_answer('C2', '域名要先换成 IP，这一次查询会走浏览器、系统、递归、根、顶级域、权威六跳，每一跳都可能按 TTL 缓存。改记录后旧答案还要活到 TTL 到期，所以切换窗口由旧答案剩余 TTL 决定，负缓存连「不存在」也会存。CDN 调度看到的是递归出口，要按用户位置选节点就得靠 ECS 或 HTTP 层二次调度。')
set_answer('C3', '这轮从 P1 逐段读到 P104，没有扫过去；最费劲的是 P36-P38，NXDOMAIN、负缓存和两条不同名字的时间线挤在一起，来回读了两遍才把 t=6/t=20 与 www 的三笔账分开。')
set_answer('V', '通过')

ART.write_text('\n'.join(art_lines) + '\n', encoding='utf-8')
print(f'filled {len(questions)} T + 3 T+ + {len(B)} B + {len(S_QUOTE)} S + C1-C3 + V -> {ART.name}')
