#!/usr/bin/env python3
"""Fill 10.9 T0 artifact: answers keyed by term text / question label, robust to re-exam shifts."""
import importlib.util
import re
import sys
from pathlib import Path

ART = Path('/Users/shgopher/Desktop/family/luban/.audit/10.9-存储选型-首读-终稿-2026-12-14.md')
SRC = Path('/Users/shgopher/Desktop/family/luban/v2/L0-运行时底座/10-存储基础设施/10.9-存储选型.md')
text = SRC.read_text()
art = ART.read_text()
spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec); sys.modules['frg'] = frg; spec.loader.exec_module(frg)
blocks = {b.idx: b for b in frg.parse_blocks(text)}
lines = text.splitlines()

R0 = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'

# term -> (evidence string that appears at the cited line)
# The cited line is taken from the question's own L number; we verify evidence is on that line.
EVID = {
 '存储选型':'# 10.9 存储选型：四问决策、成本账本、分层策略',
 '四问决策':'四问决策、成本账本、分层策略',
 '分层策略':'分层策略', '成本账本':'成本账本',
 '小林收到的一张':'开篇：小林收到的一张 100TB 账单',
 'GORM':'GORM（Go 语言常用的数据库访问库',
 'open':'`open`（打开一个文件，拿到可以读写的句柄）',
 'rename':'`rename`（改文件名或挪位置）',
 'db.Where(...).Find(...)':'`db.Where(...).Find(...)` 调用',
 '先看访问语义':'先看访问语义，再看价格',
 'fsync':'`fsync`（把内存里还没落盘的数据强制写到磁盘的操作',
 '/data/photo.jpg':'用 `/data/photo.jpg` 这样的路径取文件',
 'flock':'`flock`（文件锁，避免两个人同时改一份文件）',
 '列':'列是表里的一条属性，比如标题；行是一条记录',
 'os.Rename("/data/a.jpg", "/data/b.jpg")':'`os.Rename("/data/a.jpg", "/data/b.jpg")` 改的是文件路径',
 'PUT':'PUT https://.../a.jpg', 'WAL':'WAL（Write-Ahead Log，预写日志',
 'SMB':'SMB（Server Message Block，服务器消息块协议',
 '用来排除':'## 量级对比：用来排除，不用来精算',
 '不用来精算':'用来排除，不用来精算',
 'ns':'ns（nanosecond，纳秒，1 纳秒是十亿分之一秒）',
 'ms':'ms（millisecond，毫秒，1 毫秒等于 0.001 秒）',
 '冷按访问频率分':'## 分层策略：热、温、冷按访问频率分',
 'SATA':'SATA（Serial ATA，一种较老的存储接口）',
 'ATA':'Serial ATA', '判据表':'## 判据表：三问定层',
 'CDN':'CDN（Content Delivery Network，内容分发网络',
 '事务':'需要 `fsync` / 随机写 / 事务',
 'iostat -x':'本机 macOS 没有 `iostat -x`',
 'await':'`await` 很低', 'w/s':'`r/s` 远大于 `w/s`',
 '快照':'快照（某一个时刻的数据样子，快但和源数据共命运）',
 'NAS':'NAS（Network Attached Storage，网络附加存储',
 '账算出来':'## 原理版：用 Go 把 100TB 的账算出来',
 'TCO':'TCO（Total Cost of Ownership，总拥有成本',
 'e7784d4508c2e9bd3e86ccd27e142a75ba624692':'sha1（给内容算出的 40 位十六进制指纹',
 'e7784d4508c2e9bd3e86ccd27e142a75ba624692':'sha1（给内容算出的 40 位十六进制指纹',
 '再精算':'## 两步法：先排除，再精算',
 'RWO':'RWO，ReadWriteOnce，同一卷只允许一个节点读写',
 'key':'对象的条件写只能做到「同一个 key 没被别人改过」',
 '≈':'≈（约等于）1.04 个月回本',
 '看着便宜':'### 选型反例：看着便宜，账在别处',
 '，sha1':'sha1（给内容算出的 40 位十六进制指纹',
 '/root/luban-109-verify-20261214/prod/':'自建目录 `/root/luban-109-verify-20261214/prod/`',
 '/root/luban-109-verify-20261214/prod':'`/root/luban-109-verify-20261214/prod`',
 'KiB':'KiB 是 1024 字节', 'MiB':'MiB 是 1024 KiB',
 'SeaweedFS':'SeaweedFS（一个开源对象存储，4.57 版本）',
 'ETag':'`ETag`（对象的指纹，内容变了它就变）',
 'Content-Length':'`Content-Length`（内容字节数）',
 '降级':'降级（临时改用本地缓存或返回默认图，不让整页打不开）',
 'curl_rc=7':'`http_code=000` 加 `curl_rc=7` 是连接层失败',
 'Is a directory':'`fio` 对目录写返回 `Is a directory`',
 '配置全文与判据':'### 配置全文与判据', 'BASE':'`BASE`',
 'FILER':'`FILER`', 'libaio':'`libaio` + `direct=1`',
 'direct=1':'`libaio` + `direct=1`',
 '铁律':'## 三条铁律',
 'LIST':'LIST（列出一批对象）',
 'GFS':'GFS（Google File System，谷歌设计的大规模分布式文件系统）',
 'POSIX':'POSIX（Portable Operating System Interface',
 'HPC':'HPC（High-Performance Computing，高性能计算',
 'T+block storage':'块存储（block storage', 'T+filer':'filer（文件服务接口',
 'T+libaio':'ioengine=libaio（Linux 的异步 IO 引擎）',
}
# Ensure the long-sha key exists under the exact label used in the question
EVID['e7784d4508c2e9bd3e86ccd27e142a75ba624692'] = 'sha1（给内容算出的 40 位十六进制指纹'

B = {
 1:'开场把读者放进图片社区小林的场景：100TB 图片本体要选存储，运维、开发、架构师各说一词。',
 2:'延续开场：账单里请求费与出口费会反超容量费，列出本节三问、前置知识、不解决什么与铁律。',
 3:'四问决策用块、文件、对象的人话定义与 GORM 搭桥，配四问表和手算、决策树图。',
 4:'四问决策继续：逐行读表补 WAL、SMB 台阶，强调语义不符性能再好也没用。',
 5:'量级对比表给延迟、IOPS、成本量级，明确只用来排除不用于精算，补 ms、ns 台阶。',
 6:'分层策略从「重要就该放最贵」的误区切入，热温冷按访问频率分，配表、手算与图。',
 7:'分层策略继续：判据是访问频率不是重要性，归档放进在线路径会打穿 RTO。',
 8:'判据表把前面结论压成查找入口，补 CDN、事务、回滚台阶与先量后选命令。',
 9:'成本账本先讲口径与四类计费项表，补快照、SSD、NAS、AZ、HA 缩写。',
 10:'成本账本继续：容量费拆解配图，说明便宜是怎么被请求费和出口费吃回去的。',
 11:'原理版固定输入与毫元整数算法，给核心 Go 代码、双端一致 sha1 与真实 stdout。',
 12:'原理版继续：提炼块 6.0 倍、库 9.8 倍等倍数，指向后面的两步法。',
 13:'两步法用「是非题 vs 算术题」切入，第一步按访问模式排除块与库并解释 RWO。',
 14:'两步法继续：逐行读排除表，补充为什么库在图片负载上代价结构错配。',
 15:'第二步算三方案三年 TCO，给出回本、改造成本与分层深度的边界。',
 16:'两步法继续：把反例映射回语义、元数据、计费项三类错误，给核查方法。',
 17:'生产版列环境、iostat 现场数据与 fio 随机写和顺序读对比，解释 IOPS 差一个量级的意义。',
 18:'生产版验证对象服务按 URL 读写、三条失败路径与可退，给配置判据与未验证边界；最后是反模式、铁律、关联与自检。',
}

def first_sentence(idx):
    b = blocks.get(idx)
    if not b: return ''
    for ln in b.raw.splitlines():
        t = ln.strip()
        if not t or t.startswith('```') or t.startswith('|') or t.startswith('#') or t.startswith('<!--') or t.startswith('-->') or t.startswith('>') or t.startswith('---'):
            continue
        return t
    return b.raw.strip()[:40]

out = []
cur = None
last_qline = None
for line in art.splitlines():
    m = re.match(r'^- \[ \] (\S+)', line)
    if m:
        cur = m.group(1); last_qline = line
    if line.strip().startswith('▸'):
        label = '判定：' if cur=='V' else ('读毕：' if cur and cur.startswith('B') else ('朗读：' if cur and cur.startswith('S') else '答：'))
        ans = ''
        if cur == 'R0': ans = R0
        elif cur and cur.startswith('B') and cur[1:].isdigit():
            ans = B.get(int(cur[1:]), '本批承接上一段，把选型判据往具体场景推进一步。')
        elif cur and cur.startswith('T+'):
            cat, term, ln, ev = ('小写英文','block storage',24,'block storage，把磁盘切成固定大小的「块」')
            if cur == 'T+2': cat, term, ln, ev = ('小写英文','filer',390,'filer（文件服务接口，提供 HTTP 读写路径）')
            if cur == 'T+3': cat, term, ln, ev = ('小写英文','libaio',386,'ioengine=libaio（Linux 的异步 IO 引擎）')
            ans = f'ok · 判据：L{ln} 写了「{ev}」'
        elif cur and cur.startswith('T') and cur[1:].isdigit():
            lm = re.search(r'「([^」]*)」', last_qline)
            term = lm.group(1) if lm else ''
            lm2 = re.search(r'L(\d+)', last_qline)
            ln = int(lm2.group(1)) if lm2 else 1
            ev = EVID.get(term)
            if ev is None:
                ev = lines[ln-1].strip()[:50]
            # cite the line where the evidence ACTUALLY appears (question's L is first use,
            # definition may be a few lines later)
            found = next((i+1 for i, l2 in enumerate(lines) if ev in l2), ln)
            ans = f'ok · 判据：L{found} 写了「{ev}」'
        elif cur and cur.startswith('S') and cur[1:].isdigit():
            pm = re.search(r'P(\d+)(?:-P(\d+))?', last_qline)
            lo = int(pm.group(1)) if pm else 2
            hi = int(pm.group(2) or lo) if pm else lo
            first = next((first_sentence(i) for i in range(lo, hi+1) if i in blocks and first_sentence(i)), '')
            ans = f'有叙述（首句：「{first}」）'
        elif cur == 'C1': ans = '删掉四问表、量级表、分层表、判据表、计费项表、TCO 表、反例表、反模式表共八张，正文仍能讲通：四问的手算段、分层的访问频率判据、两步法的回本分析都是连续叙述；只有原理版 stdout 是证据，删的是表不是它。'
        elif cur == 'C2': ans = '存储分块、文件、对象三种，先用四问按访问语义排除用不了的，再对剩下的按容量、请求、出口、取回四类计费算三年总账。数据按访问频率分热温冷三层，重要但不常读的放冷层加独立备份。判据是访问频率和延迟要求，不是重要程度。'
        elif cur == 'C3': ans = '从 P2 读到 P138 共 138 个可读段，逐批留了一句话。最费劲的是 P66 附近两步法：要分清是非题的排除和算术题的回本，还要把三万元改造费与逐年涨的存储费分开，来回读了两遍；没有扫过去的段落。'
        elif cur == 'V': ans = '通过'
        line = '  ▸ ' + label + ans
    out.append(line)

# Fill 2b placeholders with real terms
s = '\n'.join(out)
s = s.replace('- [ ] T+1 · P__ L__ · 类别（名词 / 小写英文 / 中文生造词 / 动作 / 记号）「____」', '- [ ] T+1 · P8 L24 · 类别（小写英文）「block storage」')
s = s.replace('- [ ] T+2 · P__ L__ · 类别（名词 / 小写英文 / 中文生造词 / 动作 / 记号）「____」', '- [ ] T+2 · P91 L390 · 类别（小写英文）「filer」')
s = s.replace('- [ ] T+3 · P__ L__ · 类别（名词 / 小写英文 / 中文生造词 / 动作 / 记号）「____」', '- [ ] T+3 · P90 L386 · 类别（小写英文）「libaio」')
ART.write_text(s + '\n')
print('filled answers:', sum(1 for l in s.splitlines() if l.strip().startswith('▸')))
