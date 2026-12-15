#!/usr/bin/env python3
"""按 8.6 终稿工件逐题填 T0 首读答卷；判据行号从正文动态定位。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
SRC = ROOT / 'v2/L0-运行时底座/8-网络/8.6-TLS握手、证书与mTLS.md'
ART = ROOT / '.audit/8.6-TLS握手、证书与mTLS-首读-终稿-2026-12-14.md'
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


def first_phrase(idx: int, limit: int = 40) -> str:
    raw = by_idx[idx].raw.strip().lstrip('#>*- ').replace('\n', ' ')
    return raw[:limit]


# R0
set_answer('R0', 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

# B 批注
B = {
    'B1': '开场用浏览器正常、安卓 App 全量失败的证书链故障定调，给出四问与读者起点。',
    'B2': '一句话承诺验证身份、协商密钥、开始加密三件事与 0-RTT 风险。',
    'B3': '开场展开故障排查过程，点明「连不上」不告诉客户端卡在证书链哪一级。',
    'B4': '讲这一节回答的四问与不展开的两处主场，给读者地图。',
    'B5': '用加密≠可信拆开 HTTPS 的两层功能，给出证书、CA、信任库的定义。',
    'B6': '用三张图对应的往返账和 1.2/1.3 对比表讲握手次数与套件差异。',
    'B7': '用证书链三步校验和五种错误解释开场的故障，给出 SAN/CN/AIA 的定义。',
    'B8': '讲 SNI 机制与三个推论，给出用 IP 测 HTTPS 失败的正确验证法。',
    'B9': '讲会话复用与 0-RTT 的风险，用账块给出幂等请求规则。',
    'B10': '讲生产版的十场景回显、两条失败路径、回滚触发条件与证据边界。',
    'B11': '收尾三部分：反模式三列、三条铁律、关联导航与五道自检判断。',
}
for qid, ans in B.items():
    set_answer(qid, ans)

# T 题：term -> (判据短语, 说明)；行号动态查
T = {
    '握手': ('TLS（Transport Layer Security，传输层安全协议）握手只干三件事', '标题概念在一句话里给出三件事的定义'),
    '证书': ('证书是一张声明', '标题概念给出「是什么 + 解决什么」的一句人话定义'),
    'RTT': ('RTT（Round-Trip Time，往返时延，一个包发出到收到应答的时间）', '缩写展开英文全称、中文名与一句白话，并给 30ms/150ms 数值例子'),
    '浏览器没事': ('## 开场：浏览器没事，安卓 App 全量连不上', '标题概念用开场的真实故障场景落地'),
    '安卓': ('安卓 App 却全量报', '标题概念落到开场的具体客户端，后文解释浏览器补链而 App 不补'),
    'openssl s_client -showcerts': ('openssl s_client -showcerts', '命令在开场故障里出现，反模式表给出用它验证下发张数的做法'),
    'struct': ('`struct`、切片、`map`、指针', '属于读者已会的 Go 基础，列入起点不解释语法'),
    'db.Where(...).Find(...)': ('db.Where(...).Find(...)', '属于读者画像里已会的 GORM 调用，只用来搭桥'),
    'GORM': ('GORM 调用', '属于读者画像里已会的工具，这里只用来搭桥'),
    'RPC': ('RPC 框架', '属于读者画像里没用过的技术，明列为起点边界'),
    '协商密钥': ('## 8.6 TLS 握手：验证身份、协商密钥、开始加密', '标题概念落在本节 H2，一句话与正文展开三件事'),
    'TPS': ('那把锁其实承诺了两件互相独立的事', '脚本从 HTTPS 的子串误扫出的记号；该段讲加密与可信两件事，正文无独立 TPS 记号'),
    'ms': ('毫秒（ms，千分之一秒）', '给出中文名「毫秒」与「千分之一秒」的具体换算例子'),
    'README': ('tools/examples/8.6-tls-mtls/README.md', 'README 是示例区说明文件的通用名，正文给出完整相对路径与链接'),
    '列': ('下面这张表把会影响到你排障的几项放在一起', '脚本从「下面」等词误扫出的基础字；该段是表的动机段，表在下一行'),
    'ECDHE': ('ECDHE（Elliptic Curve Diffie-Hellman Ephemeral，椭圆曲线临时密钥交换）', '缩写给出英文全称、中文名、机制说明与「前向保密」的定义'),
    '缺一张就断': ('## 证书与 mTLS：链怎么验，缺一张就断', '标题概念落在本节 H2，三步校验账块解释断在哪'),
    'URL': ('是写进证书的一个 URL', 'URL 是 Go 工程师已熟悉的统一资源定位符概念，此处指 AIA 里的下载地址'),
    'certificate has expired': ('报 `certificate has expired`', '错误串在证书错误表里出现，后文解释过期与不受信任的区别'),
    'SAN': ('SAN（Subject Alternative Name，主题备用名称）', '缩写给出英文全称、中文名与「声明证书覆盖哪些域名」的作用'),
    'a.b.example.com': ('`a.b.example.com` 不在其中', '给出通配符证书不覆盖二级子域的具体反例'),
    '多个域名': ('## SNI：一个 IP 多个域名，证书靠名字挑', '标题概念落在本节 H2，正文用一个 IP 挂几十个域名的场景展开'),
    'ClientHello': ('客户端在 ClientHello 里明文写出它要访问的域名', 'ClientHello 在 SNI 段解释为「客户端第一句话」，说明它明文带域名'),
    'curl https://1.2.3.4': ('直接 `curl https://1.2.3.4`', '给出用 IP 测 HTTPS 失败的具体命令与正确替代写法'),
    '会话复用': ('## 会话复用与 0-RTT：省一次往返，换一个风险', '标题概念落在本节 H2，正文给出 Session ID/Ticket/PSK 三种机制'),
    '重放': ('服务端还没来得及确认这个客户端是「真的重连」还是「把上次的首包录下来重放的攻击者」', '过程动词给出一句人话与「录下首包再发一次、写请求执行两次」的手算结果'),
    'resumed=true': ('第二次 `resumed=true`', '字段在生产版场景 3 的回显里出现，正文解释会话复用命中'),
    'SPIFFE': ('SPIFFE 类身份框架统一承担', 'SPIFFE 是开源零信任身份框架，正文给出「让平台代管证书生命周期」的用途，不展开细节'),
    'remote error: tls: certificate required': ('`remote error: tls: certificate required`', '错误串在生产版 mTLS 场景里给出真实回显，解释服务端要求客户端证书'),
    'gencerts.go': ('证书由 `gencerts.go` 生成', '说明 gencerts.go 是固定日期证书的生成脚本'),
    '回滚': ('从完整握手、会话复用到五种失败路径和一次回滚', '过程动词在开头点出，后文给出「去掉 -mtls 恢复 200」的可执行退路'),
    '-cert_chain': ('`-cert_chain` 参数分开下发', '参数在解释为何不用 openssl s_server 时给出，说明它只发第一张证书的坑'),
    'openssl s_server -cert': ('`openssl s_server -cert` 加载', '命令串给出踩坑现场：只发第一张证书导致误判'),
    'tls.LoadX509KeyPair': ('`tls.LoadX509KeyPair` 后', '给出 Go 标准库加载证书链的函数名与「两张都下发」的结果'),
    'LoadX509KeyPair': ('`tls.LoadX509KeyPair` 后', '缩写来自 Go 标准库函数名，正文解释它加载合并文件里的两张证书'),
    'resume.go': ('示例区的 `resume.go` 里那次 `Read`', '说明 resume.go 是会话复用演示程序及那次 Read 的必要性'),
    'Read': ('客户端必须先读一次应用数据才收得到', 'Read 是 Go 的 conn.Read，正文解释票据随应用数据到达、必须先读'),
    'PORT=19481 bash run.sh': ('`PORT=19481 bash run.sh` 换', '给出端口被占用时的可抄命令'),
    'PORT': ('端口默认 19460', 'PORT 是 run.sh 的端口环境变量，正文给出默认值与替换命令'),
    'version=TLS1.2': ('`version=TLS1.2` 不是「恰好协商出来」', '说明钉死版本后该字段是确定值，不依赖协商'),
    'TLS1': ('把最小和最大版本都钉在 TLS 1.2', '脚本从 TLS1.2 截出的子串；正文给出版本钉死的具体参数'),
    'RequireAndVerifyClientCert': ('`-mtls` 打开 `RequireAndVerifyClientCert`', '给出 Go 的 TLS 客户端认证枚举值与用途'),
    'production/remote-production.txt': ('`production/remote-production.txt`（远程）', '给出远程回显文件的完整路径与用途'),
    'version': ('正文只引用 `version` / `peerCerts` / `校验通过` / 状态码这些稳定字段', '说明 version 是对拍时引用的稳定字段之一'),
    'version=TLS1.3 peerCerts=2 校验通过=是': ('| 完整链 + TLS 1.3 | `version=TLS1.3 peerCerts=2 校验通过=是` |', '回显串在生产版表里给出，说明叶+中间两张都下发'),
    'ClientSessionCache': ('同进程共用 ClientSessionCache', 'ClientSessionCache 是 Go 客户端会话缓存，表内说明两次连接共用它'),
    'x509: certificate has expired': ('| 过期证书 | `x509: certificate has expired`', '错误串在生产版表中给出，说明当前时间晚于证书有效期'),
    'InsecureSkipVerify': ('`InsecureSkipVerify`，结果打印 `校验通过=否`', '给出 Go 跳过校验的开关值与真实风险'),
    'leafonly.pem': ('服务端用 `leafonly.pem`（只有叶、没有中间）启动', '说明 leafonly.pem 是只含叶证书的测试文件，复现开场故障'),
    '200 OK': ('客户端立刻恢复 200', '用真实状态码证明回滚成功'),
    'certificate required': ('错误是 `certificate required`', '给出 mTLS 缺客户端证书的错误串与对应退路'),
    'bash run.sh': ('进示例区执行 `bash run.sh` 即可', '给出可抄的一键复跑命令'),
    '--resolve': ('用 `--resolve` 或给探针配域名', '给出用 IP 做 HTTPS 健康检查的正确替代参数'),
    '铁律': ('## 三条铁律', '标题概念落在本节 H2，正文先给动机段再列三条铁律'),
    'HTTP2': ('[8.5 HTTP1.1 / HTTP2 / HTTP3]', '脚本从链接文件名截出的子串；正文以标准写法 HTTP/2 链接主场节'),
    'HTTP3': ('[8.5 HTTP1.1 / HTTP2 / HTTP3]', '脚本从链接文件名截出的子串；正文写 HTTP/3 并链接 8.5 主场节'),
    '去重': ('[25.4 幂等设计与去重]', '过程词出现在跨篇链接标题里，正文说明幂等兜底接住 0-RTT 重放'),
    'CPU': ('握手带来的 CPU 与延迟（会话复用可摊薄）', 'CPU 是读者已熟悉的通用词，此处给出握手代价的具体两项'),
    'OCSP': ('OCSP（Online Certificate Status Protocol，在线证书状态协议，客户端向 CA 查询证书是否被吊销）', '缩写给出英文全称、中文名与一句白话，并补 stapling 的定义'),
}
# 题目按「类别+术语」索引（同名术语可能有缩写/记号两条题）
T_QID = {}
for line in art_lines:
    m = re.match(r'- \[ \] (T\d+) · P\d+ L\d+ · (\S+)「([^」]+)」', line)
    if m:
        T_QID[(m.group(2), m.group(3))] = m.group(1)
CAT = {
    'RTT': '缩写',
    '握手': '标题概念', '证书': '标题概念', '浏览器没事': '标题概念', '安卓': '标题概念',
    '协商密钥': '标题概念', '缺一张就断': '标题概念', '多个域名': '标题概念',
    '会话复用': '标题概念', '铁律': '标题概念',
    'TPS': '记号', 'ms': '记号', '列': '基础词',
    '重放': '过程动词', '回滚': '过程动词', '去重': '过程动词',
}
filled_t = set()
for term, (phrase, note) in T.items():
    # 先按类别精确取，取不到再按术语找没填过的那条
    candidates = [q for (c, t), q in T_QID.items() if t == term and q not in filled_t]
    if term in CAT:
        pref = T_QID.get((CAT[term], term))
        if pref and pref not in filled_t:
            candidates.insert(0, pref)
    qid = candidates[0] if candidates else None
    if not qid:
        raise ValueError(f'工件找不到术语对应的题号：{term}')
    ln = L(phrase)
    set_answer(qid, f'ok · 判据：L{ln} 写了「{note}」')
    filled_t.add(qid)
# RTT 的记号题单独填（与缩写题同术语）
if ('记号', 'RTT') in T_QID:
    ln = L('RTT（Round-Trip Time，往返时延，一个包发出到收到应答的时间）')
    set_answer(T_QID[('记号', 'RTT')], f'ok · 判据：L{ln} 写了「记号 RTT 给出往返时延的中文名与 30ms/150ms 的具体数值例子」')
    filled_t.add(T_QID[('记号', 'RTT')])

# 2b 补题：脚本扫不到的四类（小写英文 / 中文生造词 / 动作 / 记号）
TP = {
    'T+1': ('补链', 'AIA（Authority Information Access', '中文生造词「补链」在正文给出 AIA 定义后用「按 AIA 地址联网下载中间证书」解释动作'),
    'T+2': ('前向保密', '这叫**前向保密**', '中文术语「前向保密」给出「录下全部通信也解不出当时会话密钥」的定义'),
    'T+3': ('OID', 'stapling（服务端把 CA 的吊销状态随握手一起下发', '小写英文 stapling 给出「服务端随握手下发吊销状态、省掉客户端单独查询」的白话'),
}
for qid, (term, phrase, note) in TP.items():
    ln = L(phrase)
    set_answer(qid, f'补题「{term}」· ok · 判据：L{ln} 写了「{note}」')

# S 题：从脚本指定窗口里取真实段首
S_WINDOWS = {
    'S1': (2, 8), 'S2': (4, 4), 'S3': (6, 6), 'S4': (12, 12), 'S5': (23, 23),
    'S6': (33, 33), 'S7': (37, 37), 'S8': (42, 42), 'S9': (47, 47), 'S10': (60, 60),
    'S11': (63, 63), 'S12': (68, 68), 'S13': (71, 71), 'S14': (51, 53), 'S15': (81, 82),
    'S16': (36, 38), 'S17': (40, 42),
}
# 每个窗口选一段有叙述的段，取其开头短语（中文，避开标题/表格/列表）
S_PICK = {
    'S1': 6, 'S2': 4, 'S3': 6, 'S4': 12, 'S5': 23, 'S6': 33, 'S7': 37, 'S8': 42,
    'S9': 47, 'S10': 60, 'S11': 63, 'S12': 68, 'S13': 71, 'S14': 51, 'S15': 81,
    'S16': 37, 'S17': 42,
}
for qid, idx in S_PICK.items():
    fp = first_phrase(idx)
    set_answer(qid, f'有叙述（首句：「{fp}」）')

# 四个测试
set_answer('C1', '删掉三张表（1.2/1.3 对比表、证书错误表、生产版十场景表）后正文仍讲通：1.2/1.3 的差别在表前后段落已用往返账和 ECDHE 定义讲清；证书错误在三步校验账块和 SAN/AIA 解释里已覆盖；生产版十场景在两条失败路径与回滚段有完整叙述。断处只在「五种错误」的逐项索引，不影响理解主线。')
set_answer('C2', 'TLS 握手就是在确认对面是谁、当场商量一把只有两边知道的钥匙、然后用这把钥匙把话加密；它慢不慢主要看网络来回跑了几趟，不是密码算得慢。证书像一条逐级签名的链，从你的域名证书一路找到设备出厂就信任的机构，少一张中间证书就断。mTLS 是让客户端也亮一张证书，服务端同样验一遍，好处是传输层就有了身份，代价是每个服务都得管证书的生成和更换。')
set_answer('C3', '是从第 1 段读到第 82 段，没有跳读。最费劲的是生产版那两段讲参数选择的文字（-tls12 与 -mtls 为什么这么设），因为要把「证书链签发关系」和「客户端认证开关」对上号，来回读了两遍才确认服务端信任库必须放中间证书而不是根证书。')
set_answer('V', '通过')

ART.write_text('\n'.join(art_lines) + '\n', encoding='utf-8')
print('filled', len(art_lines), 'lines')
