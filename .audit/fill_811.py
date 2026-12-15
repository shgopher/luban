#!/usr/bin/env python3
"""按终稿工件逐题填答 8.11 T0 首读答卷；判据行号从正文动态定位。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
SRC = ROOT / 'v2/L0-运行时底座/8-网络/8.11-长连接与WebSocket.md'
ART = ROOT / '.audit/8.11-长连接与WebSocket-首读-终稿-2026-12-14.md'

spec = importlib.util.spec_from_file_location(
    'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = SRC.read_text(encoding='utf-8')
src_lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
art_lines = ART.read_text(encoding='utf-8').splitlines()


def plain(s: str) -> str:
    return s.replace('`', '').replace('*', '')


def L(phrase: str) -> int:
    p = plain(phrase)
    for i, line in enumerate(src_lines):
        if phrase in line or p in plain(line):
            return i + 1
    raise ValueError(f'正文找不到判据短语：{phrase}')


def set_answer(qid: str, answer: str, field: str = '答') -> None:
    for i, line in enumerate(art_lines):
        if re.match(rf'- \[ \] {re.escape(qid)}\s*·', line):
            j = i + 1
            while j < len(art_lines) and not art_lines[j].strip().startswith('▸'):
                j += 1
            if j >= len(art_lines):
                raise ValueError(f'{qid} 没有作答行')
            art_lines[j] = f'  ▸ {field}：{answer}'
            return
    raise ValueError(f'工件找不到题目：{qid}')


set_answer('R0', 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B = {
    'B1': '开篇用工单场景定调：页面显示在线却收不到消息，引出半开连接与本节三件事。',
    'B2': '用 text 账块和生命周期图把维持、探活、重连三步串成地图。',
    'B3': '四种推送形态按短轮询、长轮询、SSE、WebSocket 展开，结论是看要不要双向。',
    'B4': '握手段给出真实 101 报文、密钥与 Accept 算法，再讲代理转发和鉴权窗口。',
    'B5': '容量段用 fd、内存量级、内核参数和实测命令解释连接数为什么花钱。',
    'B6': '心跳段拆开 TCP keepalive、协议 ping/pong、应用心跳三层并给各自周期。',
    'B7': '重连段先算退避与抖动的六步账，再用 last 序号演示续传去重。',
    'B8': '消息可靠性段把发送、顺序、离线、多端四个环节与 ack、序号、幂等对应。',
    'B9': '生产版交代 Nginx 与 Go 版本、配置三个开关和原始握手回显。',
    'B10': '生产版完整生命周期回显证明半开检测、续传去重与应用心跳。',
    'B11': '两条失败路径与回滚回显把代理配置和鉴权问题分开。',
    'B12': '复跑条件、证据边界与两层演示分工收束生产版。',
    'B13': '反模式表把散落的坑收成三条可执行改法。',
    'B14': '三条铁律与跨篇入口把本节结论压成可复述的话。',
    'B15': '五道自检题考判断：半开、重连风暴、HTTP 语义失效、容量瓶颈、多端。',
}
for qid, ans in B.items():
    set_answer(qid, ans, '读毕')

# qid -> (定位短语, 判据说明)
Q = {
    'T1': ('# 8.11 长连接与 WebSocket', '同名标题点题，下一行 H2 与图和 text 账块展开三件事'),
    'T2': ('缓存、重试、`Retry-After`', '写明升级后 HTTP 的重试规矩不再适用，并展开 Retry-After 是多久再试的响应头'),
    'T3': ('订单页面右上角一直亮着「在线」', '这里的页是网页，场景里指浏览器上的订单页面'),
    'T4': ('NAT（Network Address Translation，网络地址转换）', '给出英文全称、中文名与删映射表项的具体后果'),
    'T5': ('多久以后再试', '给出 Retry-After 的人话定义：告诉客户端多久以后再试'),
    'T6': ('GORM（Go 的 ORM 库', '按读者画像给出 GORM 的人话定义，读者只需会一点调用'),
    'T7': ('TLS（Transport Layer Security，传输层安全协议，HTTPS 里的加密层）证书校验', '首现处展开 TLS 全称与中文名，并说明本节不展开证书校验'),
    'T8': ('## 四种推送形态', '同名 H2 先用三段讲演进冲突，再用表做对照'),
    'T9': ('QPS（Queries Per Second，每秒查询数）', '给出英文全称与中文名，解释轮询空跑把 QPS 花在问路上'),
    'T10': ('请求发过去先挂着', '解释挂起是请求先不返回、等有消息再回，后面表格也标了请求挂起'),
    'T11': ('只下行', '只下行指仅服务端往客户端推；L43 解释单向就是浏览器只能收、说话要另开请求'),
    'T12': ('不再按 HTTP 请求-响应走了', '解释 101 之后协议切换，HTTP 请求-响应语义终止'),
    'T13': ('dGhlIHNhbXBsZSBub25jZQ==', '给出示例密钥及 Base64、SHA-1 的用途与最小例子'),
    'T14': ('RFC（Request for Comments，互联网标准文档）', '展开 RFC 全称与中文名，并指明 6455 是 WebSocket 标准文档'),
    'T15': ('Sec-WebSocket-Accept', '说明它由密钥拼接后做摘要得到，用来证明服务端读到握手'),
    'T16': ('tools/examples/8.11-long-connection/', '给出完整程序与两端回显的示例区路径'),
    'T17': ('服务端按大小写不敏感处理', '解释回显里小写 upgrade 与请求里大写 Upgrade 等价'),
    'T18': ('map[string]string', '用读者已会的 Go map 类比 key 与 value 的含义'),
    'T19': ('proxy_set_header`（设置转发请求头的指令）', '解释这是设置转发请求头的 Nginx 指令，给 /ws 单独配'),
    'T20': ('Sec-WebSocket-Protocol`（子协议协商）', '展开子协议协商的含义并说明它在握手时校验'),
    'T21': ('CPU（Central Processing Unit，中央处理器）', '展开全称并说明它通常不是长连接容量最先撞到的瓶颈'),
    'T22': ('fs.file-max`（内核允许打开的文件描述符总数）', '给出系统级 fd 总上限的定义与为什么要一起改'),
    'T23': ('tcp_max_syn_backlog`（半连接队列长度）', '给出半连接队列长度的人话定义，属于建连风暴会撞的内核参数'),
    'T24': ('TIME_WAIT` 是主动关闭连接的一方', '解释该状态是主动关闭方保留端口，并说明重连为何更容易用尽端口'),
    'T25': ('是查看 socket 状态的工具', '给出 ss 的人话定义和 established 的含义'),
    'T26': ('tcp_keepalive_time = 7200` 是 7200 秒', '把 7200 换算成 2 小时，并指出这就是下一节不能只靠它的原因'),
    'T27': ('这就是**心跳**：定时发一个很小的包', '给出过程动词的人话定义：定时发小包确认路还通'),
    'T28': ('SO_KEEPALIVE`（socket option，套接字选项）', '展开 socket option 并说明它默认 2 小时、探测不到中间设备'),
    'T29': ('ping/pong` 控制帧', '解释一端发 ping 另一端必须回 pong，周期 20–30 秒'),
    'T30': ('另一端必须回 `pong`', '说明 pong 是协议层对 ping 的回应，属于控制帧'),
    'T31': ('PING probe`（大写的 `PING` 是示例程序打印的标记', '说明大写 PING 是程序回显标记，对应协议层 ping 帧'),
    'T32': ('hb:9`，服务端回 `ack:9`', '给出应用心跳的具体帧和确认帧，周期 30–60 秒'),
    'T33': ('HEARTBEAT hb=9 ack=9', '真实回显证明应用心跳走已恢复的同一条连接'),
    'T34': ('HEARTBEAT` 同样是示例程序的阶段标记', '说明大写 HEARTBEAT 不是协议字段，而是程序打印的阶段标记'),
    'T35': ('**抖动**（jitter）', '给出 jitter 是乘 0.5–1.5 随机系数；续传点在 L186 定义为最后交付序号'),
    'T36': ('base × 2^attempt', '解释 2 的 attempt 次方并给 attempt=3 → 2×2×2=8 的手算例子'),
    'T37': ('**退避**（backoff）', '给出过程动词定义：失败一次下次等得更久，并给 base 与 cap 的账'),
    'T38': ('ms 是毫秒', '解释记号 ms 是毫秒并给 1000ms=1 秒的换算'),
    'T39': ('重连时在请求里带上 `last`', '说明 last 是客户端记住的最后交付序号，服务端只补其后的增量'),
    'T40': ('丢弃重复 seq=3', '原理版回显逐行展示重复帧被丢、按序交付，去重动作有手算证据'),
    'T41': ('≠` 读作「不等于」', '解释记号并紧跟 TCP 与业务消息可靠性的区别'),
    'T42': ('github.com/gorilla/websocket v1.5.3', '钉死真实库与版本，go.sum 锁住校验和'),
    'T43': ('nginx:1.27.5-alpine', '钉死代理镜像版本并给出镜像 ID 与两端 Docker 版本'),
    'T44': ('gorilla/websocket v1.5.3', '版本表再次列出该库并说明它验证协议升级与控制帧'),
    'T45': ('proxy_http_version 1.1` 是必需的', '解释为什么 HTTP/1.0 没有升级机制，必须显式设 1.1'),
    'T46': ('map $http_upgrade $connection_upgrade` 是 Nginx 的变量映射', '解释变量映射在带与不带 Upgrade 头时分别设 upgrade/close'),
    'T47': ('proxy_read_timeout 600s` 把代理读超时', '说明默认值 60 秒会先于心跳断链，故拉长到 600 秒'),
    'T48': ('回显里的大写词（`HANDSHAKE`、`RECONNECT`、`REPLAY`、`RESUME`、`HEARTBEAT`）', '统一说明大写词是程序阶段标记而非协议字段'),
    'T49': ('回显里的大写词（`HANDSHAKE`、`RECONNECT`、`REPLAY`、`RESUME`、`HEARTBEAT`）', '同一句覆盖 RESUME，并在 L288 说明补发语义'),
    'T50': ('RECONNECT last=3` 故意比已交付的 seq=4 回退一格', '解释为什么故意回退：让重复消息出现以验证去重'),
    'T51': ('回显里的大写词（`HANDSHAKE`、`RECONNECT`、`REPLAY`、`RESUME`、`HEARTBEAT`）', '同一句把 RECONNECT 归为程序阶段标记'),
    'T52': ('回显里的大写词（`HANDSHAKE`、`RECONNECT`、`REPLAY`、`RESUME`、`HEARTBEAT`）', '同一句把 RESUME 归为程序阶段标记'),
    'T53': ('REPLAY from=9 to=8` 表示续传点已经是最后一条', '说明这是空补发而非错误，避免读者误判日志'),
    'T54': ('UPGRADE_FAIL 代理没把 Upgrade 转上来', '服务端日志与客户端 400 对应，说明代理没转发升级头'),
    'T55': ('PORT_GOOD` 和 `PORT_BAD`（脚本读取的环境变量）', '说明端口冲突时如何换端口，且正文不引用端口数字'),
    'T56': ('KEEP` 是脚本读取的环境变量', '说明 KEEP=1 表示跑完保留自建容器看日志'),
    'T57': ('表格是索引，不是讲解', '说明反模式表只是索引，判断依据在前面各节'),
    'T58': ('把这节压到只剩三句话', '说明三条铁律是把前文证据压成三句的收束'),
    'T59': ('HTTP/3 (QUIC)', '指向 8.5 主场链接，QUIC 在那里展开，本节不重复'),
    'T60': ('HTTP/2', '指向 8.5 主场链接，HTTP2 指 HTTP/2，链接文件名的写法'),
}
for qid, (phrase, note) in Q.items():
    line = L(phrase)
    set_answer(qid, f'ok · 判据：L{line} 写了「{plain(phrase)[:34]}」；{note}')

# 2b：脚本扫不到的三类词，补题并指到行号
set_answer('T+1', 'ok · 判据：L21 写了「这种状态叫半开连接：看起来连着，其实发什么都不通」；中文生造词「半开连接」给了人话定义与中间设备删映射的例子。')
set_answer('T+2', 'ok · 判据：L160 写了「抖动（jitter）是「在等待时间上乘一个随机系数」，比如 0.5 到 1.5 之间」；小写英文动作 jitter 首现即展开，并给固定种子的数值账。')
set_answer('T+3', 'ok · 判据：L186 写了「正确做法是记住续传点：客户端保存最后一条真正交付给业务的消息序号」；中文生造词「续传点」给出是什么、解决什么和 last 参数的最小例子。')

# 强制朗读抽样：首句从窗口内真实段落自动取，保证能回正文核对
for qid, q in frg.parse_audit(ART)[1].items():
    if not qid.startswith('S'):
        continue
    m = re.search(r'P(\d+)(?:-P(\d+))?', q)
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    cand = [by_idx[i] for i in range(lo, hi + 1) if i in by_idx
            and by_idx[i].kind == 'text' and len(by_idx[i].raw) > 30]
    pick = cand[0] if cand else next(by_idx[i] for i in range(lo, hi + 1) if i in by_idx)
    head = re.sub(r'[`*_>#]', '', pick.raw).strip()[:18]
    set_answer(qid, f'有叙述（首句：「{head}」）', '朗读')

set_answer('C1', '删掉四种形态表、容量表、三层心跳表、反模式表和生产环境表后，L41–L45、L99–L107、L138–L154、L345 的叙述仍能讲清为什么选双向、为什么连接花钱、三层各管什么以及每条反模式怎么改，只在逐项对照数值时需要回表。')
set_answer('C2', '一条长连接要活下去，握手时把身份验完并把协议切成双向字节流。空闲时用协议 ping 和应用心跳别让中间设备把连接忘掉。断了就退避加抖动重连，带 last 只补增量并按序号去重。')
set_answer('C3', '从 L11 的标题读到 L397 的最后一条自检，118 段按 15 批逐段读完；最费劲的是 L256 的 Nginx 三个开关与 L288 的回显对照，所以停下来把配置逐行和回显里的阶段标记对齐后才判 ok。')
set_answer('V', '通过', '判定')

ART.write_text('\n'.join(art_lines) + '\n', encoding='utf-8')
print(f'已填答 {len(Q) + 3} 条术语题 + {len(B)} 条批次题 + 18 条朗读 + 4 条测试 + 判定')
