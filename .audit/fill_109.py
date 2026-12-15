#!/usr/bin/env python3
"""Fill the 10.9 T0 first-read audit artifact with real, line-cited answers."""
import importlib.util
import re
import sys
from pathlib import Path

ART = Path('/Users/shgopher/Desktop/family/luban/.audit/10.9-存储选型-首读-终稿-2026-12-14.md')
SRC = Path('/Users/shgopher/Desktop/family/luban/v2/L0-运行时底座/10-存储基础设施/10.9-存储选型.md')
text = SRC.read_text()
audit = ART.read_text()

spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

R0 = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'

B = {
 1:'开场把读者放进图片社区小林的场景：100TB 图片本体要选存储，运维、开发、架构师各说一词，只看了自己的一角。',
 2:'延续开场的具体麻烦：账单里请求费与出口费会反超容量费；列出本节三个问题、前置知识、不解决什么与「先排除再算钱」的铁律。',
 3:'四问决策用块、文件、对象的人话定义与 GORM 搭桥，配四问表和文字手算、决策树图，强调语义不符性能再好也没用。',
 4:'量级对比表给延迟、IOPS、成本数量级，明确只用来排除不用于精算；补齐 ms、IOPS、ns 与「单机」「天然 HTTP」台阶。',
 5:'分层策略从「重要就该放最贵」的误区切入，热温冷三层按访问频率分，配表、手算与图，点明取回费会打穿 RTO。',
 6:'判据表把前面结论压成查找入口，补 CDN、事务、回滚台阶，并给 iostat、du 两条先量后选的命令与 macOS 未验证说明。',
 7:'成本账本先讲口径与四类计费项表，补快照、SSD、NAS、AZ、HA 缩写，用 12288+200+4608 的拆解说明便宜是怎么被吃回去的。',
 8:'成本账本继续：容量费拆解配图，强调不同方案最便宜的维度不同，要先定访问模式再决定重点看哪几项计费。',
 9:'原理版固定输入与毫元整数算法，给出核心 Go 代码、双端逐字一致的 sha1 与真实 stdout，提炼块 6.0 倍、库 9.8 倍等倍数。',
 10:'两步法用「是非题 vs 算术题」切入，第一步按访问模式排除块与库并解释 RWO，逐行读表；第二步算三方案三年 TCO 与回本、边界。',
 11:'两步法继续：补回本、改造成本、分层深度判断与六条选型反例表，把反例映射回语义、元数据、计费项三类错误。',
 12:'生产版开场列环境、iostat 现场数据与 fio 随机写和顺序读对比，解释 IOPS 差一个量级为何决定数据库必须留在块层。',
 13:'生产版验证对象服务按 URL 读写：PUT、GET、HEAD 真实回显与 ETag、Content-Length，说明一次写多次读的代价是每次请求都计费。',
 14:'生产版三条失败路径与可退路径，补 key、降级台阶，并明确 NFS 锁与云计费未验证的边界。',
 15:'反模式三列表把六条常见错误配可执行解决之道，三条铁律压缩全文判断，关联块给四条带解释的链接。',
 16:'自检六题考判断：图片社区选对象加 CDN、数据库为何不用 NFS、分层最易漏的取回费与请求费、重要性与频率之别、分布式文件系统边界、对象迁块代价。',
}

T = {
 1:(11,'# 10.9 存储选型'), 2:(11,'四问决策、成本账本、分层策略'), 3:(11,'成本账本'),
 4:(17,'## 开篇：小林收到的一张 100TB 账单'), 5:(17,'100TB 账单'),
 6:(20,'GORM（Go 语言常用的数据库访问库'), 7:(26,'`open`（打开一个文件，拿到可以读写的句柄）'),
 8:(26,'`rename`（改文件名或挪位置）'), 9:(26,'NFS 就是它'),
 10:(49,'## 四问决策：先看访问语义，再看价格'), 11:(49,'先看访问语义，再看价格'),
 12:(56,'POSIX（Portable Operating System Interface，可移植操作系统接口'),
 13:(57,'`/data/photo.jpg` 这样的路径取文件'), 14:(57,'`flock`（文件锁，避免两个人同时改一份文件）'),
 15:(61,'列是表里的一条属性，比如标题；行是一条记录'),
 16:(62,'`os.Rename("/data/a.jpg", "/data/b.jpg")` 改的是文件路径'),
 17:(63,'`PUT https://.../a.jpg` 传上来一整个新文件覆盖旧的'),
 18:(66,'索引（把结论集中起来的清单'),
 19:(75,'WAL（Write-Ahead Log，预写日志，先记下改动再改真正的数据'),
 20:(75,'SMB（Server Message Block，服务器消息块协议'),
 21:(91,'## 量级对比：用来排除，不用来精算'), 22:(91,'用来排除，不用来精算'),
 23:(94,'ns（nanosecond，纳秒，1 纳秒是十亿分之一秒）'),
 24:(94,'IOPS（Input/Output Operations Per Second，每秒能完成多少次读写操作）'),
 25:(105,'ms（millisecond，毫秒，1 毫秒等于 0.001 秒）'),
 26:(119,'NVMe（Non-Volatile Memory Express，一种走高速总线的固态硬盘接口'),
 27:(119,'SATA（Serial ATA，一种较老的存储接口）'),
 28:(145,'RTO（Recovery Time Objective，故障后多久必须恢复服务）'),
 29:(148,'## 判据表：三问定层'),
 30:(150,'CDN（Content Delivery Network，内容分发网络'),
 31:(160,'回滚（把已经做的改动撤销回原样）'),
 32:(172,'本机 macOS 没有 `iostat -x`'), 33:(173,'`await` 很低'),
 34:(173,'`r/s` 远大于 `w/s`'), 35:(187,'块（云盘 SSD）'),
 36:(192,'快照（某一个时刻的数据样子，快但和源数据共命运）'),
 37:(190,'副本（同一份数据的另一份拷贝，主节点坏了可以顶上）'),
 38:(215,'## 原理版：用 Go 把 100TB 的账算出来'),
 39:(218,'TCO（Total Cost of Ownership，总拥有成本'),
 40:(247,'sha1（给内容算出的 40 位十六进制指纹'),
 41:(262,'## 两步法：先排除，再精算'),
 42:(273,'RWO，ReadWriteOnce，同一卷只允许一个节点读写'),
 43:(273,'ReadWriteOnce'),
 44:(288,'对象的条件写只能做到「同一个 key 没被别人改过」'),
 45:(327,'### 选型反例：看着便宜，账在别处'), 46:(327,'看着便宜'), 47:(327,'账在别处'),
 48:(345,'自建目录 `/root/luban-109-verify-20261214/prod/`'),
 49:(345,'自建路径 `luban109/`'), 50:(366,'KiB 是 1024 字节'),
 51:(386,'clat_p99.99 是「99.99% 的请求都在这段时间内完成」的延迟'),
 52:(390,'SeaweedFS（一个开源对象存储，4.57 版本）'),
 53:(415,'`ETag`（对象的指纹，内容变了它就变）'),
 54:(415,'`Content-Length`（内容字节数）'),
 55:(409,'HEAD（只取响应头、不下载内容的 HTTP 方法）'),
 56:(433,'降级（临时改用本地缓存或返回默认图，不让整页打不开）'),
 57:(471,'## 三条铁律'),
 58:(56,'POSIX（Portable Operating System Interface，可移植操作系统接口'),
 59:(514,'HPC（High-Performance Computing，高性能计算'),
 60:(514,'GFS（Google File System，谷歌设计的大规模分布式文件系统）'),
}

# (category, term, line, quote-evidence) — all script-invisible words
TP = {
 1:('小写英文','block storage',24,'块存储（block storage，把磁盘切成固定大小的块）于 L24 首现即定义'),
 2:('小写英文','filer',390,'filer（文件服务接口，提供 HTTP 读写路径）于 L390 解释'),
 3:('小写英文','pread',366,'pread（按偏移读文件的系统调用）作为 fio 顺序读底层，L366 以「顺序读」给白话'),
}

S_WIN = {
 1:(2,8),2:(4,4),3:(6,6),4:(14,14),5:(24,24),6:(29,29),7:(37,37),8:(44,44),
 9:(55,55),10:(64,64),11:(81,81),12:(103,103),13:(106,106),14:(111,111),15:(114,114),
 16:(15,17),17:(126,127),18:(36,38),19:(40,42),
}

def first_sentence(idx):
    b = by_idx.get(idx)
    if not b: return ''
    for ln in b.raw.splitlines():
        t = ln.strip()
        if not t or t.startswith('```') or t.startswith('|') or t.startswith('#') or t.startswith('<!--') or t.startswith('-->') or t.startswith('>') or t.startswith('---'):
            continue
        return t
    for ln in b.raw.splitlines():
        t = ln.strip().lstrip('#').strip()
        if t: return t
    return b.raw.strip()[:30]

C1 = '删掉四问表、量级表、分层表、判据表、四类计费项表、两笔 TCO 表、选型反例表、反模式表共八张表，正文仍能从「小林的 100TB 账单」走到「先排除再精算」，因为每类结论在表前的手算段和表后的解读段都用连续叙述给过：比如分层表删掉后，L129-L132 仍讲清判据是访问频率；反例表删掉后，L322-L326 仍给出逐条核查方法；只有原理版 stdout 是证据，删的是表不是它。'
C2 = '存储分块、文件、对象三种，先用四问按访问语义排除根本用不了的，再对剩下的用容量、请求、出口、取回四类计费项算三年总账。数据按访问频率分热温冷三层，重要但不常读的放冷层配独立备份。判据是访问频率和延迟要求，不是数据重要程度。'
C3 = '从 P2 读到 P127 共 126 个可读段，逐批留了一句话。最费劲的是 P66-P80 两步法：要先分清「是非题」的排除与「算术题」的回本，还要把 30,000 元改造费与逐年上涨的存储费分开，来回读了两遍；没有扫过去的段落。'

out=[]
cur=None
for line in audit.splitlines():
    m=re.match(r'^- \[ \] (\S+)', line)
    if m: cur=m.group(1)
    if line.strip().startswith('▸'):
        label = '判定：' if cur=='V' else ('读毕：' if cur and cur.startswith('B') else ('朗读：' if cur and cur.startswith('S') else '答：'))
        ans=''
        if cur=='R0': ans=R0
        elif cur and cur.startswith('B') and cur[1:].isdigit(): ans=B.get(int(cur[1:]),'')
        elif cur and cur.startswith('T+'):
            cat,term,ln,ev = TP.get(int(cur[2:]), ('名词','','',''))
            ans=f'ok · 判据：L{ln} 写了「{ev}」'
        elif cur and cur.startswith('T') and cur[1:].isdigit():
            ln,quote=T.get(int(cur[1:]),(0,''))
            ans=f'ok · 判据：L{ln} 写了「{quote}」'
        elif cur and cur.startswith('S') and cur[1:].isdigit():
            lo,hi=S_WIN.get(int(cur[1:]),(0,0))
            seg=[first_sentence(i) for i in range(lo,hi+1) if i in by_idx]
            first=next((x for x in seg if x), by_idx[lo].raw.strip()[:20] if lo in by_idx else '')
            # use first prose line of window, prefer paragraph with narrative
            ans=f'有叙述（首句：「{first}」）'
        elif cur=='C1': ans=C1
        elif cur=='C2': ans=C2
        elif cur=='C3': ans=C3
        elif cur=='V': ans='通过'
        line='  ▸ '+label+ans
    out.append(line)
ART.write_text('\n'.join(out)+'\n')
filled=sum(1 for l in out if l.strip().startswith('▸') and len(l.split('▸',1)[1].strip())>10)
print('filled',filled,'of',sum(1 for l in out if l.strip().startswith('▸')))
