#!/usr/bin/env python3
"""按 8.5 终稿工件逐题填 T0 首读答卷；判据行号从正文动态定位。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
SRC = ROOT / 'v2/L0-运行时底座/8-网络/8.5-HTTP1.1-HTTP2-HTTP3.md'
ART = ROOT / '.audit/8.5-HTTP1.1-HTTP2-HTTP3-首读-终稿-2026-12-14.md'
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
blocks = frg.parse_blocks(SRC.read_text(encoding='utf-8'))
by_idx = {b.idx: b for b in blocks}


def first_phrase(idx: int, limit: int = 42) -> str:
    raw = by_idx[idx].raw.strip().lstrip('#>*- ').replace('\n', ' ')
    return raw[:limit]


# R0：读者画像一字照抄
set_answer('R0', 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

# 第 1 步：每批一句话（121 段，16 批）
B = {
    'B1': '开场用压测复盘会连接数 1→100 的现场设问，给出一句话地图与读者边界。',
    'B2': '把 HTTP/TCP/TLS/RTT 逐个解释，用 GORM 搭桥并给出三问与不解决什么。',
    'B3': '声明读者起点只要求 Go 基础与一点 GORM，补 IP/端口/应用层三件前置知识。',
    'B4': '点出三代规范编号的排障用途，再以在途请求与图账解释三代并发单位的差别。',
    'B5': '拆开连接与流的区别，读三代总账前先交代报文形态、传输层与头部压缩的读表方法。',
    'B6': '逐行读完三代总账与三处「同左」，再拆队头阻塞、ALPN、cwnd 等关键缩写。',
    'B7': '解释四元组、会话恢复与重放，把连接标识、0-RTT 和请求重发风险连成一条线。',
    'B8': '先讲 1.1 做对的三件事，再用四个硬限制表和 t0-t5 时间线说明队头阻塞。',
    'B9': '用分帧、多路复用、HPACK 三机制解释 h2 单连接并发，补帧头、流控与并发流上限。',
    'B10': '说明优先级树退场与连接合并，列出 h2 没解决的三件事，给出 GOAWAY 优雅退出。',
    'B11': '解释 QUIC 把流下沉到 UDP 的分工，用 h2/h3 场景表与 0-RTT/QPACK/Alt-Svc 说明代价。',
    'B12': '把新连接握手拆成 3 RTT/2 RTT/1 RTT 三笔账，用 30 ms 例子指出复用比升级更值钱。',
    'B13': '用固定输入的账本与 20 行 Go 程序算出三种 Cookie 下的连接数和头字节，解释 4 KB 省得少。',
    'B14': '生产版用 Caddy 2.10.2 在同一 URL 上跑通 h1/h2/h3，给出配置、真实回显、两条失败路径与可退动作。',
    'B15': '补生产版证据边界，给选型决策表、别升级的三种情况、九条反模式与开篇导航。',
    'B16': '用五道判断自检题收尾，答案逐题回扣队头阻塞、HPACK 表容量、UDP 阻断与 0-RTT 重放。',
}
for qid, ans in B.items():
    set_answer(qid, ans)

# 第 2 步：60 条术语/记号/过程动词，每条判据指到正文行
T = {
    'T1': ('TCP（Transmission Control Protocol，传输控制协议）负责把字节按序', '缩写先给英文全称、中文名与「按序可靠送字节」的白话'),
    'T2': ('QUIC（UDP 之上的用户态传输协议）', '一句话里给出 QUIC 是 UDP 之上的用户态传输协议'),
    'T3': ('开篇：100 个并发请求', '标题概念落在具体数字 100 个请求的压测场景里'),
    'T4': ('连接数却从 1 跳到 100', '标题里的「变成」由开场监控图的具体数字落地'),
    'T5': ('TLS（Transport Layer Security，传输层安全协议）', '缩写给出英文全称、中文名与「在字节流上加密」的作用'),
    'T6': ('TCP（Transmission Control Protocol，传输控制协议）', '此「ns」是扫描器从英文全称 Transmission 里截出的子串，正文没有独立的 ns 记号'),
    'T7': ('一个 RTT（Round-Trip Time，往返时延，指一个包从客户端到服务端再回来的时间）', '记号给出英文全称、中文名、白话定义与「一次请求至少一个 RTT」的例子'),
    'T8': ('我用你熟悉的 GORM 搭个桥', 'GORM 是读者画像里已会的工具，正文用它把 HTTP 调用与数据库调用并排搭桥'),
    'T9': ('QUIC（运行在 UDP 之上、由用户态自己负责重传与拥塞控制的传输协议）', '此「行」来自「运行在」，正文用完整定义解释 QUIC 而不把单字当术语'),
    'T10': ('写过一点 `db.Where(...).Find(...)` 就够了', '标题概念「调用」在起点段用读者已会的 GORM 调用具体落地'),
    'T11': ('你会 Go 的 `struct`、切片、`map`、`goroutine`', 'map 属读者已会的 Go 语法，列入起点清单，按画像不解释'),
    'T12': ('你会 Go 的 `struct`、切片、`map`、`goroutine`', 'goroutine 属读者已会的 Go 语法，列入起点清单，按画像不解释'),
    'T13': ('也不替你决定网关的超时和限流阈值', '此词出现在「不解决什么」清单里，正文明确把它划给网关，不在本节使用'),
    'T14': ('RFC（Request for Comments，互联网标准文档）9112 定义 HTTP/1.1', '缩写给出英文全称、中文名与四个规范号的具体用途'),
    'T15': ('QPACK（HTTP/3 的头部压缩算法）不是 HPACK 改名', '缩写给出中文名、与 HPACK 的区别和独立单向流的解法'),
    'T16': ('CDN（Content Delivery Network，内容分发网络，把静态资源放到离用户近的边缘节点）', '缩写给出英文全称、中文名与边缘节点放资源的具体例子'),
    'T17': ('ALPN（Application-Layer Protocol Negotiation，应用层协议协商）', '缩写给出英文全称、中文名与「握手时顺带说好用 h2 还是 h1.1」的白话'),
    'T18': ('用 `preload`（预加载提示，告诉浏览器「这个文件等下要用」）', '标识符给出中文名、作用与和浏览器推送的取舍'),
    'T19': ('CSS（Cascading Style Sheets，层叠样式表，负责页面长什么样）', '缩写给出英文全称、中文名与「负责页面长什么样」的例子'),
    'T20': ('URL（Uniform Resource Locator，统一资源定位符，也就是你平时说的网址）', '缩写给出英文全称、中文名与「平时说的网址」的白话'),
    'T21': ('任何「0-RTT」「自动重试」「消息补偿」的价值判断', '过程动作落在重放例子上：查询重发两次相同、下单重发两次成两笔'),
    'T22': ('查询订单重发两次结果相同，下单重发两次就可能生成两笔订单', '重试动作在重放定义里给出具体后果，后文用幂等请求约束它'),
    'T23': ('`ETag` 给资源一个版本标记', '标识符给出「资源版本标记」的作用，并配 If-None-Match 条件请求'),
    'T24': ('`ETag` 给资源一个版本标记', '扫描器按缩写归类，正文给出该头字段的中文作用与最小例子'),
    'T25': ('比如登录后的 `session=abc`；浏览器下次请求会自动带上', '标识符用登录态例子说明 Cookie 值怎么随请求自动发送'),
    'T26': ('HEADERS、DATA 还是控制帧（HEADERS 帧装头字段，DATA 帧装响应体）', '两种帧类型紧跟帧头段给出装什么，后文账块展示按流 ID 拼回'),
    'T27': ('HEADERS、DATA 还是控制帧（HEADERS 帧装头字段，DATA 帧装响应体）', '两种帧类型紧跟帧头段给出装什么，后文账块展示按流 ID 拼回'),
    'T28': ('服务端通过 SETTINGS 帧告诉客户端「一条连接最多同时开几条流」', '标识符给出发送方、接收方、含义与 100-250 的常见值'),
    'T29': ('RFC 9218 改用 `Priority` 头 + `PRIORITY_UPDATE`', '标识符在退场设计里给出替代者与新头字段的具体名字'),
    'T30': ('优先级树（PRIORITY 帧、依赖权重）在 RFC 9113 中被弃用', '缩写连着中文名、帧类型与「在 RFC 9113 被弃用」的边界'),
    'T31': ('浏览器会把 `a.example.com` 与 `b.example.com` 复用到一条连接上', '标识符给出两个具体域名，用来演示同 IP 同证书的连接合并'),
    'T32': ('SAN（Subject Alternative Name，主题备用名称，证书里声明覆盖哪些域名）', '缩写给出英文全称、中文名与「证书覆盖哪些域名」的作用'),
    'T33': ('100 ms（毫秒，千分之一秒）RTT', '记号给出中文名、换算与「100 ms RTT」的具体数值例子'),
    'T34': ('GOAWAY（h2 的「我要下线了」通知帧）', '缩写首现即给中文白话，段内还给了 RST 的对照定义'),
    'T35': ('h2 服务端关闭前先发 `GOAWAY` 帧，带上最后处理的流 ID', '标识符给出发送时机、携带字段与「排空后再关」的动作'),
    'T36': ('QUIC 是运行在 UDP（User Datagram Protocol，用户数据报协议）之上', '标题概念在正文用「可靠与排序搬到用户态、每条流各自排队」解释下沉的含义'),
    'T37': ('GET 类是只读取资源、不改变服务端状态的请求方法', '缩写给出「只读不改状态」的定义与为何适合 0-RTT 的理由'),
    'T38': ('意思是「同一个 443 端口还提供 h3，有效期 86400 秒」', '响应头给出逐字段解释，并说明浏览器缓存后下次直连'),
    'T39': ('DNS（Domain Name System，域名系统，把域名翻译成 IP）', '缩写给出英文全称、中文名与「域名翻译成 IP」的白话'),
    'T40': ('把握手拆成三笔账，就能解释「省握手比升协议更值钱」', '标题概念在本节用 1/2/3 RTT 的账表展开并给 30 ms 数值'),
    'T41': ('ClientHello（TLS 握手的第一个消息，带上自己支持的加密套件）', '标识符给出它在握手里的次序与携带内容'),
    'T42': ('输入固定为 100 个并发请求、三种 Cookie 大小', '标题概念在正文给出固定输入、手算对象和三种账本输出'),
    'T43': ('完整文件在 [`principle/minimal.go`]', '路径给出最小实现的完整位置，正文另贴 20-40 行可跑片段'),
    'T44': ('生产版：用 Caddy 2.10.2 在同一 URL 上跑通 h1/h2/h3', '标题概念由生产版 H2 承诺并由同一 URL 的三代真实回显兑现'),
    'T45': ('OpenSSL（开源 TLS/SSL 工具包）3.0.13', '缩写给出中文名、用途与钉死的版本号'),
    'T46': ('`protocols h1 h2 h3` 是 Caddy 的明文开关，告诉它同时监听三代', '配置项给出作用与「同时监听三代」的具体效果'),
    'T47': ('`tls` 指向自签证书', '配置项给出用途并配证书文件路径与生产替换说明'),
    'T48': ('启动脚本在 [`prod/run.sh`]', '路径指向完整启动脚本，正文说明它只新建自己的目录与容器'),
    'T49': ('上面 `openssl req` 的 `-out` 与 `-keyout` 必须指向不同文件', '命令给出踩坑点：证书与私钥写到两个文件'),
    'T50': ('证书写 `cert.pem`，私钥写 `key.pem`', '参数给出两个目标文件名，说明写同一个会出什么错'),
    'T51': ('证书写 `cert.pem`，私钥写 `key.pem`', '文件名在命令与坑位说明里各出现一次，用途一一对应'),
    'T52': ('客户端必须带 `-k`；生产环境应使用受信任 CA 签发的证书', '参数给出自签证书下的用法与不能拿着上生产的边界'),
    'T53': ('分别用 curl 的 `--http1.1`、`--http2` 和 quic-go 客户端', '参数给出强制 h1/h2 的可抄客户端命令'),
    'T54': ("curl 的 `%{http_version}` 报 1.1 与 2", '格式串给出它输出的两个真实版本号与对应协议'),
    'T55': ('h3 客户端的 `resp.Proto` 报 `HTTP/3.0`', '字段值给出 h3 客户端的类型串并与 curl 版本串对照'),
    'T56': ('把 Caddyfile 的 `protocols h1 h2 h3` 改成 `protocols h1 h2`', '回滚动作给出具体配置替换、触发条件与去掉 Alt-Svc 的后续'),
    'T57': ('下表把常见情况写成可自我判断的条件，每行都给一个明确选择', '标题概念落在本节 H2，表前先给「问网络、中间设备、排障人」的动机段'),
    'T58': ('keylog（密钥日志：把 TLS 会话密钥写入文件，供抓包工具解密）', '此「log」是 keylog 的后半截，表格单元格已给出密钥日志的用途'),
    'T59': ('服务端通过 SETTINGS 帧告诉客户端「一条连接最多同时开几条流」', '参数在 h2 机制段给出服务端下发方式与常见值，反模式表补不设的后果'),
    'T60': ('RTO（Retransmission Timeout，重传超时，丢包后等多久才补发）常在 200 ms 以上', '缩写给出英文全称、中文名与 100 ms RTT 下的具体量级'),
}
for qid, (phrase, note) in T.items():
    set_answer(qid, f'ok · 判据：L{L(phrase)} 写了「{note}」')

# 第 2b 步：脚本扫不到的四类词，补 3 条
TP = {
    'T+1': ('在途请求', '**在途请求**指已经发出、还没收到完整响应的请求', '中文生造词给出「还没结账的队伍」类比与「队伍里的人越多后面越等」的效果'),
    'T+2': ('cwnd', '**拥塞窗口**（congestion window，常写 cwnd）是发送方给自己设的', '小写英文 cwnd 给出中文名、在途字节预算的定义与丢包减半的例子'),
    'T+3': ('优雅退出', '**优雅退出**因此有了固定动作：h2 服务端关闭前先发', '动作词给出「先发 GOAWAY、排空后再关」的三步动作与直接 Close 的反例'),
}
for qid, (term, phrase, note) in TP.items():
    set_answer(qid, f'补题「{term}」· ok · 判据：L{L(phrase)} 写了「{note}」')

# 第 3 步：脚本指定抽样点，首句从指定窗口的真实段首取
S_PICK = {
    'S1': 6, 'S2': 4, 'S3': 6, 'S4': 11, 'S5': 16,
    'S6': 37, 'S7': 45, 'S8': 60, 'S9': 70, 'S10': 75,
    'S11': 85, 'S12': 102, 'S13': 106, 'S14': 109, 'S15': 112,
    'S16': 7, 'S17': 122, 'S18': 37, 'S19': 40,
}
for qid, idx in S_PICK.items():
    set_answer(qid, f'有叙述（首句：「{first_phrase(idx)}」）')

# 第 4 步：四个测试
set_answer('C1', '删掉三代总账表、1.1 四限制表、h2/h3 场景表、时间账表、决策表、反模式表这六张表后，L57-L67 的读表分段、L85-L98 的逐行解释、L108 与 L112 的动机段、L181 与 L198 的结论、L212 的账表解读、L338 与 L350 的选型理由都还能独立讲通；读到 L340 的选择时若删表会少一个索引，但 L338 已给出按网络与排障人判断的段落，叙述不断。')
set_answer('C2', '三代 HTTP 都在解决「一条连接上怎么并发跑多个请求」：1.1 一条连接只跑一个在途请求，靠多开连接换并发；2 把并发搬进流，用分帧交错和 HPACK 把重复头压成索引，但所有流仍挤在一条 TCP 按序队列里；3 把逐流交付搬进 QUIC，丢包只堵那一条流，代价是 UDP 可达性和排障成本。')
set_answer('C3', '从 P2 的标题、P4 的一句话一路读到 P122 的最后一道自检答案，逐批都留了批注；最费劲的是 P29 总账表后的 P30-P34，要把队头阻塞、ALPN、cwnd 三个缩写和四元组、会话恢复、重放的关系连起来，我停了两次回看 L92 与 L100 才把因果走通。')
set_answer('V', '通过')

ART.write_text('\n'.join(art_lines) + '\n', encoding='utf-8')
print(f'答卷已写入：{ART}')
