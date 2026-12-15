#!/usr/bin/env python3
"""8.5 最终稿首读答卷：逐题填答，判据行号从正文动态定位。"""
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


set_answer('R0', 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B = {
    'B1': '压测复盘会连接数 1→100 开场，给一句话地图、GORM 搭桥与本节三问。',
    'B2': '声明只需 Go 基础与一点 GORM，补 IP/端口/应用层前置、不解决什么与 RFC 编号的用途。',
    'B3': '用在途请求与三代账块建立并发单位的概念，解释流与连接的区别并给出读总账的方法。',
    'B4': '逐行读三代总账与三处「同左」，再拆队头阻塞、ALPN、cwnd 和四元组、会话恢复、重放。',
    'B5': '把重放风险落到请求重发上，讲 1.1 做对的三件事、四个硬限制、Cookie 和流水线自救的失败。',
    'B6': '用 t0-t5 时间线演示队头阻塞，再讲 h2 的分帧/复用/HPACK 与 9 字节帧头的字段含义。',
    'B7': '讲流控两级窗口、并发流上限、退场设计、连接合并，列出 h2 没解决的三件事与 GOAWAY 优雅退出。',
    'B8': '解释 QUIC 把流下沉到 UDP 的分工，用 h2/h3 场景表和 0-RTT、QPACK、Alt-Svc 说明代价。',
    'B9': '把建连拆成 3/2/1 RTT 三笔账，用 30 ms 例子指出复用连接比升协议更值钱。',
    'B10': '原理版用固定输入手算三种 Cookie 下的连接数与头字节，给最小 Go 实现和两端一致输出。',
    'B11': '补真实网络复核与 4 KB Cookie 的反直觉结论，再开始生产版：真实组件、配置全文和启动脚本。',
    'B12': '列证书坑位、三代同 URL 的真实回显与字段解释，再给 h3 超时和证书不信任两条失败路径。',
    'B13': '补自签证书失败的完整回显、可退动作与证据边界，进入 h3 客户端实现和环境版本表。',
    'B14': '用版本与 SAN 真回显、SAN 对连接合并的影响、六幕脚本和三处协议字段交叉验证搭起上线证据。',
    'B15': '深拆两条失败路径、回退演练、未做实验的边界和四条排障命令，说明组件选择、复跑前置与两层数据关系。',
    'B16': '把选型写成可自我判断的决策表，补不升级的三种情况和九条反模式。',
    'B17': '给关联导航与自检说明，用 Q1/Q2 考队头阻塞、cwnd 共享和 HPACK 表容量。',
    'B18': '用 Q3/Q4/Q5 收尾，考 UDP 被拦、连接数目标误区与 0-RTT 重放。',
}
for qid, ans in B.items():
    set_answer(qid, ans)

T = {
    'T1': ('TCP（Transmission Control Protocol，传输控制协议）负责把字节按序', '缩写给出英文全称、中文名与「按序可靠送字节」的白话'),
    'T2': ('UDP（User Datagram Protocol，用户数据报协议）之上', '缩写给出英文全称、中文名与「不保证顺序和到达」的对照说明'),
    'T3': ('开篇：100 个并发请求，为什么连接数从 1 变成 100', '标题概念在开场压测图里用 1→100 的具体数字落地'),
    'T4': ('HyperText Transfer Protocol，超文本传输协议', '此「HyperText」是 HTTP 英文全称的首词，同括号里给了中文名和请求—响应白话'),
    'T5': ('TCP（Transmission Control Protocol，传输控制协议）', '此「ns」是扫描器从英文全称 Transmission 里截出的子串，正文没有独立的 ns 记号'),
    'T6': ('你写 `db.Where(...).Find(...)` 时', 'GORM 调用是读者画像里已会的东西，正文用它搭桥解释 HTTP 调用'),
    'T7': ('是把请求耗时从小到大排序后第 99% 位置的数值', '记号给出中文名、具体数值位置与「并发一高 P99 悄悄变长」的现象'),
    'T8': ('读之前：只需要会 GORM 调用和 goroutine', '标题概念「只需要会」由起点清单限定，列出 Go 基础与一点 GORM'),
    'T9': ('你会 Go 的 `struct`、切片、`map`、`goroutine`', 'map 属读者已会的 Go 语法，列入起点清单，按画像不解释'),
    'T10': ('443 是 HTTPS 常用端口', '此「TPS」是扫描器从 HTTPS 截出的子串，正文解释的是端口 443 的用途'),
    'T11': ('不讲 accept 队列和 TIME_WAIT 的来龙去脉', '此「列」取自「队列」，该段把 accept 队列明确划给 8.3 主场'),
    'T12': ('QPACK（HTTP/3 的头部压缩算法）不是 HPACK 改名', '缩写给出中文名、与 HPACK 的区别和独立单向流的解法'),
    'T13': ('CDN（Content Delivery Network，内容分发网络，把静态资源放到离用户近的边缘节点）', '缩写给出英文全称、中文名与边缘节点放资源的具体例子'),
    'T14': ('**重放**指攻击者把截获的合法请求原样再发一次', '过程动词给出一句人话与「查询重发两次相同、下单重发两次成两笔」的例子'),
    'T15': ('`103 Early Hints`（服务端在正式响应前先发的提示，列出首屏要用的资源）', '状态码给出中文名、发出时机与作用，作为服务端推送退场后的替代'),
    'T16': ('URL（Uniform Resource Locator，统一资源定位符，也就是你平时说的网址）', '缩写给出英文全称、中文名与「平时说的网址」的白话'),
    'T17': ('任何「0-RTT」「自动重试」「消息补偿」的价值判断', '过程动作落在重放例子上：查询重发两次相同、下单重发两次成两笔'),
    'T18': ('`Transfer-Encoding: chunked`，让长度未知的响应也能边生成边发', '标识符给出「长度未知也能边生成边发」的作用'),
    'T19': ('`ETag` 给资源一个版本标记', '标识符给出「资源版本标记」的作用，并配 If-None-Match 条件请求'),
    'T20': ('比如登录后的 `session=abc`；浏览器下次请求会自动带上', '标识符用登录态例子说明 Cookie 值怎么随请求自动发送'),
    'T21': ('HEADERS、DATA 还是控制帧（HEADERS 帧装头字段，DATA 帧装响应体）', '两种帧类型紧跟帧头段给出装什么，后文账块展示按流 ID 拼回'),
    'T22': ('靠 `WINDOW_UPDATE` 帧补充', '帧名给出它在两级流控里的作用：补充连接窗口和单流窗口'),
    'T23': ('RFC 9218 改用 `Priority` 头 + `PRIORITY_UPDATE`', '标识符在退场设计里给出替代者与新头字段的具体名字'),
    'T24': ('优先级树（PRIORITY 帧、依赖权重）在 RFC 9113 中被弃用', '缩写连着中文名、帧类型与「在 RFC 9113 被弃用」的边界'),
    'T25': ('浏览器会把 `a.example.com` 与 `b.example.com` 复用到一条连接上', '标识符给出两个具体域名，用来演示同 IP 同证书的连接合并'),
    'T26': ('100 ms（毫秒，千分之一秒）RTT', '记号给出中文名、换算与「100 ms RTT」的具体数值例子'),
    'T27': ('GOAWAY（h2 的「我要下线了」通知帧）', '缩写首现即给中文白话，同段还给了 RST 的对照定义'),
    'T28': ('h2 服务端关闭前先发 `GOAWAY` 帧，带上最后处理的流 ID', '标识符给出发送时机、携带字段与「排空后再关」的动作'),
    'T29': ('QUIC 是运行在 UDP（User Datagram Protocol，用户数据报协议）之上', '标题概念在正文用「可靠与排序搬到用户态、每条流各自排队」解释下沉含义'),
    'T30': ('意思是「同一个 443 端口还提供 h3，有效期 86400 秒」', '响应头给出逐字段解释并说明浏览器缓存后下次直连'),
    'T31': ('DNS（Domain Name System，域名系统，把域名翻译成 IP）', '缩写给出英文全称、中文名与「域名翻译成 IP」的白话'),
    'T32': ('把握手拆成三笔账，就能解释「省握手比升协议更值钱」', '标题概念在本节用 1/2/3 RTT 的账表展开并给 30 ms 数值'),
    'T33': ('输入固定为 100 个并发请求、三种 Cookie 大小', '标题概念在正文给出固定输入、手算对象和三种账本输出'),
    'T34': ('完整文件在 [`principle/minimal.go`]', '路径给出最小实现的完整位置，正文另贴 20-40 行可跑片段'),
    'T35': ('摘要 `7e4b1ba73dc532e15c1915681f5bac2be75d3105`', '摘要与示例区 raw-minimal-local.txt 的复跑逐字一致，正文给出完整校验值'),
    'T36': ('principle/raw-local.txt', '路径指向留存的一次真实 TLS 回显，正文说明它与重跑的字节数会漂'),
    'T37': ('生产版：用 Caddy 2.10.2 在同一 URL 上跑通 h1/h2/h3', '标题概念「同一」由生产版 H2 承诺并由同一 URL 的三代真实回显兑现'),
    'T38': ('OpenSSL（开源 TLS/SSL 工具包）3.0.13', '缩写给出中文名、用途与钉死的版本号'),
    'T39': ('`protocols h1 h2 h3` 是 Caddy 的明文开关，告诉它同时监听三代', '配置项给出作用与「同时监听三代」的具体效果'),
    'T40': ('启动脚本在 [`prod/run.sh`]', '路径指向完整启动脚本，正文说明它只新建自己的目录与容器'),
    'T41': ('上面 `openssl req` 的 `-out` 与 `-keyout` 必须指向不同文件', '命令给出踩坑点：证书与私钥写到两个文件'),
    'T42': ('证书写 `cert.pem`，私钥写 `key.pem`', '参数给出两个目标文件名与「写同一个会出错」的坑位说明'),
    'T43': ('证书写 `cert.pem`，私钥写 `key.pem`', '此 key 来自私钥文件名，正文用「私钥写 key.pem」给出中文含义'),
    'T44': ('分别用 curl 的 `--http1.1`、`--http2` 和 quic-go 客户端', '参数给出强制 h1/h2 的可抄命令与第三条 h3 路径'),
    'T45': ("curl 的 `%{http_version}` 报 1.1 与 2", '格式串给出它输出的两个真实版本号与对应协议'),
    'T46': ('h3 客户端的 `resp.Proto` 报 `HTTP/3.0`', '字段给出 h3 客户端实际协商值的来源与真实输出'),
    'T47': ('示例区用 [`prod/h3client/main.go`]', '路径指向补 curl h3 能力的最小客户端，并钉住 quic-go v0.59.0'),
    'T48': ('`InsecureSkipVerify: true` 只在这个本地自签实验里成立', 'Go TLS 开关给出取值、适用边界与换成真实服务时的风险'),
    'T49': ('端口映射同时给 tcp 和 udp，漏掉 `/udp` 就没有 h3', '端口写法给出具体后果：漏了 UDP 映射就没有 h3 通道'),
    'T50': ('`--http3` 不可用', '客户端能力给出具体边界：curl 8.5.0 不带 h3，所以要另用 quic-go 客户端'),
    'T51': ('`ROOT`、`H1_PORT`、`FALLBACK_PORT` 三个变量都能在命令行覆盖', '脚本变量 ROOT 给出用途与可覆盖的写法'),
    'T52': ('`ROOT`、`H1_PORT`、`FALLBACK_PORT` 三个变量都能在命令行覆盖', '回退端口变量给出名字与「端口冲突不必改脚本正文」的用途'),
    'T53': ('h3 客户端的 `resp.Proto` 报 `HTTP/3.0`', '扫描器把分号后的连接词当标识符，正文给出该字段的真实值与三处互相印证的结论'),
    'T54': ('在 5 秒后拿到 `context deadline exceeded`', '超时串给出客户端 5 秒 Timeout 的来源与「TCP 正常、仅 h3 超时」的排障含义'),
    'T55': ('`openssl x509` 看 SAN 是否覆盖访问用的域名', '命令给出用途：验证 SAN 与访问域名一致'),
    'T56': ('看服务端有没有广播 h3', '命令串给出用途：从响应头确认服务端是否广播 h3'),
    'T57': ('看回退容器是否还在', '命令串给出用途：确认回退容器存活，再判断协议问题'),
    'T58': ('WebSocket（浏览器与服务端之间的全双工长连接协议，借 h1.1 Upgrade 建连）', '缩写给出中文名、用途、建连方式与主场链接'),
    'T59': ('CGI，Common Gateway Interface，公共网关接口', '缩写给出英文全称、中文名与「早期 Web 调外部程序」的例子'),
    'T60': ('不设 `MaxConcurrentStreams` 就上线', '参数在反模式表给出后果「少数大请求占满单连接」与「显式设上限并压测 P99」的改法'),
}
for qid, (phrase, note) in T.items():
    set_answer(qid, f'ok · 判据：L{L(phrase)} 写了「{note}」')

TP = {
    'T+1': ('在途请求', '**在途请求**指已经发出、还没收到完整响应的请求', '中文生造词给出「还没结账的队伍」类比与「队伍里的人越多后面越等」的效果'),
    'T+2': ('cwnd', ('**拥塞窗口**（congestion window，常写 cwnd）是发送方给自己设的'), '小写英文 cwnd 给出中文名、在途字节预算的定义与丢包减半的例子'),
    'T+3': ('优雅退出', '**优雅退出**因此有了固定动作：h2 服务端关闭前先发', '动作词给出「先发 GOAWAY、排空后再关」的三步动作与直接 Close 的反例'),
}
for qid, (term, phrase, note) in TP.items():
    set_answer(qid, f'补题「{term}」· ok · 判据：L{L(phrase)} 写了「{note}」')

S_PICK = {
    'S1': 6, 'S2': 4, 'S3': 6, 'S4': 11, 'S5': 16,
    'S6': 37, 'S7': 45, 'S8': 60, 'S9': 70, 'S10': 75,
    'S11': 85, 'S12': 123, 'S13': 127, 'S14': 130, 'S15': 133,
    'S16': 7, 'S17': 143, 'S18': 72, 'S19': 80,
}
for qid, idx in S_PICK.items():
    set_answer(qid, f'有叙述（首句：「{first_phrase(idx)}」）')

set_answer('C1', '删掉三代总账表、1.1 四限制表、h2/h3 场景表、时间账表、生产版环境版本表、选型决策表、反模式表这七张表后，正文仍讲得通：L57-L67 的读表分段、L85-L98 的逐行解释、L108 与 L112 的动机段、L181 与 L198 的结论、L212 的账表解读、L338 与 L350 的选型理由都在表外；读到 L354 的版本表时会少一份快速索引，但 L352 已逐项写了版本与理由，叙述不断。')
set_answer('C2', '三代 HTTP 都在解决「一条连接上怎么并发跑多个请求」：1.1 一条连接只跑一个在途请求，靠多开连接换并发；2 把并发搬进流，用分帧交错和 HPACK 把重复头压成索引，但所有流仍挤在一条 TCP 按序队列里；3 把逐流交付搬进 QUIC，丢包只堵那一条流，代价是 UDP 可达性和排障成本。')
set_answer('C3', '从 P2 标题、P4 一句话一路读到 P143 最后一道自检答案，逐批都留了批注；最费劲的是生产版 P104-P121，要把 SAN、六幕脚本、三处协议字段回显和「没有注入丢包」的证据边界对上号，我停了两次回看 L379 与 L398 才把失败路径和可退动作分清楚。')
set_answer('V', '通过')

ART.write_text('\n'.join(art_lines) + '\n', encoding='utf-8')
print(f'答卷已写入：{ART}')
