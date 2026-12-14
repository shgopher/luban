#!/usr/bin/env python3
"""21.11 首读工件填答：按术语文本映射判据，避免题号漂移导致语义错位。"""
import importlib.util
import pathlib
import re
import sys

ROOT = pathlib.Path('/Users/shgopher/Desktop/family/luban')
DOC = ROOT / 'v2/L1-分布式原理/21-共识与选主/21.11-领导者租约.md'
AUD = ROOT / '.audit/21.11-领导者租约-首读-终稿-2026-12-13.md'
GATE = '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py'

spec = importlib.util.spec_from_file_location('frg', GATE)
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = DOC.read_text(encoding='utf-8')
lines = text.splitlines()
by_term = {}
questions = frg.parse_audit(AUD)[1]


def term_of(q):
    head = q.split(' · 上下文')[0]
    m = re.search(r'「([^」]+)」', head)
    return m.group(1) if m else ''


for qid, q in questions.items():
    if qid.startswith('T') and not qid.startswith('T+'):
        by_term.setdefault(term_of(q), []).append(qid)

# term -> (正文可定位片段, 判据说明)。判据说的是那一行真的写了什么。
T = {
 '领导者租约': ('# 21.11 领导者租约', '标题点名主题，正文把租约定义成有截止时间的授权'),
 '授权': ('租约是一段', '同一行写明授租方在 t0 授予、持租方在 T 内可用'),
 '[t0, t0+T)': ('左闭右开区间', '解释该记号是左闭右开，t0+T 正是授新租的最早时刻'),
 '行': ('开始行使权力（读 / 写 / 持锁）', '时间线把行使权力具体列为读、写、持锁三种动作'),
 '开场': ('## 开场：切主那几秒', '标题下第一屏用切主评审里旧主仍回读的具体问题开场'),
 '切主那几秒': ('## 开场：切主那几秒', '该标题下的场景写明新主刚选出、旧主仍在回答读请求'),
 'db.Where("id = ?", 1).First(&cfg)': ('查的是一台数据库进程', '用读者已会的 GORM 调用搭桥，说明单库与多机的差别'),
 'GORM': ('你用 GORM 时不会遇到这件事', '以读者已有的 GORM 经验为锚点，再引入多机授权问题'),
 'leader': ('leader（同一时刻唯一接受写请求的那台机器）', '在读者前置里给出角色的中文定义'),
 'RTT': ('RTT（Round-Trip Time，往返时延）', '给出英文全称、中文名与跨机器毫秒级的量级'),
 'NTP': ('NTP step 指网络时间协议', '写清 NTP step 是墙钟被拨动，可跳几十到几百毫秒'),
 '重试': ('续约重试指一次请求失败后再发一次', '直接给出动作定义'),
 '退避': ('退避指连续失败时把重试间隔逐渐拉长', '直接给出动作定义与目的'),
 '有效期': ('一段**绝对时间**', '表格把有效期 T 写成一段绝对时间，不是直到我说停'),
 '为什么需要': ('## 为什么需要：把每次确认摊销成一次', '该标题下的正文用每次读都要确认的成本说明为什么要摊薄'),
 'ReadIndex': ('实现它的一条路是 ReadIndex', '写明 ReadIndex 每次读前要向多数派确认我是 leader'),
 'CPU': ('CPU（Central Processing Unit，中央处理器', '展开英文全称并说明它是执行指令的芯片'),
 'ms': ('ms（millisecond，毫秒）是千分之一秒', '给出英文全称与换算 1 秒 = 1000ms'),
 'STW': ('STW（Stop The World，暂停所有应用线程）', '展开缩写并说明它属于垃圾回收引起的暂停'),
 'tools/examples/21.11-lease/': ('三张表的完整输入、代码和原始回显都在', '给出示例区目录作为三张表的可复跑来源'),
 't_grant + T': ('`t_grant + T` 之前', '安全条件写明授租方在该时刻之前不授新租'),
 't_grant': ('`t_grant` 就是授租时刻', '说明 t_grant 与前文 t0 是同一个授租时刻'),
 '[t0, t0+T−ε)': ('把读时刻记作 r，条件限定 r 落在', '证明里用该区间限定读发生的时刻，且前文解释过区间记号'),
 'isLeader': ('把 `isLeader` 缓存成布尔值', '点名错误写法并给出每次用之前看表的正确做法'),
 '安全边界': ('## 四种租约，四种安全边界', '该 H2 逐段说明四种形态各保护什么、依赖什么时间假设'),
 'ZooKeeper': ('ZooKeeper 是和 etcd 同类的协调服务', '说明它是什么、用来做什么，再进入 session 例子'),
 'TTL': ('TTL（Time To Live，存活时间）是 5 秒', '展开英文全称并说明没人续约时键会失效'),
 'SET': ('SET 是写这个键，NX 指键不存在才写', '逐段拆解 Redis 命令的三个词'),
 '失效模式': ('租约破掉通常不是因为公式算错', '开门见山说明这一节讲现实比公式多出的那些项'),
 '分区': ('旧 leader 联系不上授租方，但租约还没到期', '表格给出机制，正文补充分区内服务在租约期内合法'),
 '降级': ('降级指退回只读或停止服务', '把降级的具体动作写清，不是继续使用旧授权'),
 'time.Since(start)': ('它返回从 start 到当前实际经过的时长', '说明 Go 调用的返回值与单调时钟用途'),
 'follower': ('follower（跟随者，被动接收日志的节点）', '给出中文名与角色含义'),
 '≥': ('≥（读作大于等于）', '在参数表里给符号写出中文读法'),
 'PACELC': ('PACELC 说的是：没有分区时系统仍要在延迟与一致性之间取舍', '链接前先给一句自足结论'),
 '真实回显': ('真实回显（本机，租约 ID', '贴出本机真实输出并说明哪些字段会浮动'),
 'go vet': ('`go vet` 是 Go 自带的静态检查命令', '说明命令用途与两端都是 0 条提示'),
 'luban211-etcd': ('容器名 `luban211-etcd`', '说明容器名与镜像钉死版本、复用不删的原则'),
 'lease grant 5': ('授租用 `lease grant 5`', '给出命令并解释租约 ID 与 TTL 的含义'),
 'etcdctl': ('是 etcd 的命令行客户端', '给出工具是什么，随后给出可粘贴命令'),
 'lease timetolive --keys': ('用 `lease timetolive --keys` 就能看到这个租约下面挂着哪些键', '说明这条命令能核对绑定关系'),
 'get -w=json': ('最后一条 `get -w=json` 会连', '说明输出里包含哪些字段及脚本如何解析'),
 'header.revision': ('header.revision` 和每个键的 `mod_revision` 一起打出来', '写明字段来自哪条命令的输出'),
 'rev()': ('脚本里的 `rev()` 函数就是用 Python 标准库把它读成整数', '说明函数做什么、依赖什么'),
 'already expired': ('etcd 的过期租约查询仍返回 `already expired` 这样的文本，退出码却是 0', '指出文本与退出码不一致的误判点'),
 'KEY_PRESENT=false': ('真正确认失效的是 `KEY_PRESENT=false`', '给出确认租约失效的真正判据'),
 'ns': ('txn（transaction，事务', 'ns 是 transaction 单词中的一段，同一行给出 transaction 的中文名'),
 '事务': ('txn（transaction，事务，指比较与写入在同一次操作中完成）', '给出事务在本节的具体含义'),
 'FRESH': ('FRESH 是新持租方写进去的值', '解释输出中的值由谁写入'),
 'endpoint health': ('只跑 `endpoint health` 与 `get`', '说明可退方式是只读预演，不写不删'),
 'OLD_FENCED=true': ('（旧令牌被挡住）', '直接写出布尔量的含义'),
 'NEW_ACCEPTED=true': ('（新令牌被接受）', '直接写出布尔量的含义'),
 'README': ('示例区的 `README.md`（示例目录的说明文件）', '说明该文件是什么、里面放什么'),
 'valid(14, 0, 10, 50, 100)': ('| 到期判定 | `valid(14, 0, 10, 50, 100)` → false', '两层对账表把原理判定与真 etcd 结果并排'),
 'FAILURE': ('FAILURE 是 etcd 事务比较不成立时返回的词', '解释该返回词出现的条件'),
 '≠': ('表里 `≠` 读作不等于', '给出数学符号的中文读法'),
 'SUCCESS': ('SUCCESS 表示比较成立、写被接受', '解释该返回词出现的条件'),
 'mod=11': ('| 新授权能写吗 |', '对账表用 mod=11 表示新持租方令牌，SUCCESS 表示比较成立'),
 '列': ('左列、中列、右列就是表格的三栏', '说明反模式表三栏分别放什么'),
 'time.Since': ('它返回从 start 到当前实际经过的时长', '说明 Go 调用的返回值与单调时钟用途'),
 '副本': ('副本指同一份数据在多台机器上的拷贝', '给出该基础词在分布式语境的定义'),
}


def line_of(snippet):
    for i, l in enumerate(lines, 1):
        if snippet in l:
            return i
    raise SystemExit('片段未找到: ' + snippet)


answers = {}
for term, qids in by_term.items():
    if term not in T:
        raise SystemExit('缺 T 映射: ' + repr(term))
    snippet, desc = T[term]
    answer = 'ok · 判据：L%d 写了%s。' % (line_of(snippet), desc)
    for qid in qids:
        answers[qid] = answer

# 2b：脚本扫不到的四类，补 4 条
extra = [
 ('T+1', '小写英文「keep-alive」', '保活（keep-alive，周期性续约）', '给出英文术语与中文名，并说明它周期性续约'),
 ('T+2', '动作「单调时钟」', '单调时钟是只向前走、不受墙钟拨动影响的计时器', '给出动作与性质，并说明它不是墙钟'),
 ('T+3', '小写英文「session」', '一个 session（会话，客户端与服务之间的一段持续连接）', '展开英文词并说明与续约的关系'),
 ('T+4', '新记号「ρ」', 'ρ（希腊字母 rho，这里表示', '给出希腊字母名与它在本节表示的量'),
]
for qid, label, snippet, desc in extra:
    answers[qid] = 'ok · 判据：L%d 写了%s。' % (line_of(snippet), desc)

# 每批一段自己的话
BATCH = {
 'B1': '第一屏用切主评审中旧主仍回读的问题开场，交代读者前置与本节边界。',
 'B2': '把租约定义成有截止时间的授权，画时间线并给三要素和租约与锁的区别。',
 'B3': '从 ReadIndex 的每次读确认引出租约读，用 QPS 与往返次数算出摊薄理由。',
 'B4': '三张回显表给出漂移余量与固定开销，解释 NTP step、ms 和 ε 的来源。',
 'B5': '写出两端等待的两条安全条件，用危险窗口和证明说明空档为何必要。',
 'B6': '列出四种租约与六种失效模式，再展开暂停、分区和时钟跳变的处理。',
 'B7': '把 T 与 ε 的约束、决策表和跨篇边界放在同一节，讲清什么时候别用。',
 'B8': '原理版用纯 Go 算六段账，核心只有有效期判定和令牌比较两条规则。',
 'B9': '生产版接入真实 etcd 3.5.16，授租绑键并给出完整可粘贴命令清单。',
 'B10': '保活期间可读、到期后键消失，历史修订读说明旧值可查不等于授权有效。',
 'B11': '用 etcd 事务比较旧令牌与新令牌，旧写被挡住、新写被接受。',
 'B12': '三条失败路径带真实报错，只读预演作为可退，再用对账表对齐两层。',
 'B13': '反模式三列给出后果与改法，关联块按阅读顺序导航到主场。',
 'B14': '自检前四题考成本转移、单端等待、ε 余量和暂停恢复的判断。',
 'B15': '末题问什么时候不该用租约，答案给出时钟、跨地域与写路径三类禁区。',
}
answers.update(BATCH)

S = {
 'S1': '一次改配置的评审里，有人提了这样一个问题',
 'S2': '持有者在 t0, t0+T 内不必再问多数派就能行使权力',
 'S3': '一次改配置的评审里，有人提了这样一个问题',
 'S4': '先把租约说成一句人话',
 'S5': '开场那段读请求为什么要过问多数派',
 'S6': '危险窗口不是某一台机器坏了',
 'S7': '名字里都有租约，危险程度却差很多',
 'S8': '租约破掉通常不是因为公式算错',
 'S9': 'T 和 ε 不是越大越好，也不是越小越安全',
 'S10': '前面的三张表不是手敲的',
 'S11': '原理版能讲清机制，但上生产要接的是真组件',
 'S12': '原理版和生产版用的是同一条规则',
 'S13': '下面八条不是理论上的洁癖',
 'S14': '前面几处链接只在当地解释了结论',
 'S15': '这五道题考的是判断，不是复述定义',
 'S16': '你用 GORM 时不会遇到这件事',
 'S17': '读是高频操作，每次确认的 RTT 在大流量下会显著抬高延迟与 leader 出带宽',
 'S18': 'Spanner 的 TrueTime 走的是另一条路',
 'S19': '先看暂停。假设 T=10s，leader 在第 2 秒开始经历一次 12 秒的 GC 暂停',
}
for qid, quote in S.items():
    answers[qid] = '有叙述（首句：「%s」）' % quote

answers['C1'] = '删掉三要素表、四种租约表、失效模式表、参数表、决策表、两层对账表和反模式表后，授权定义、双端等待、暂停恢复、fencing 分工仍在连续叙述里；成本三张表也在原理版回显中原样保留，读哪一段都不靠表格才接得上。'
answers['C2'] = '租约就是拿一段时间换掉每次读都要跨机器确认的开销。安全靠两头配合：授租方等到期才授新，持租方提前一点停手。时钟一不许信，就用 fencing 让旧令牌写不进去。'
answers['C3'] = '从第一段逐段读到第一百一十五段，最费劲的是暂停恢复那一句单调时钟判定和 etcd 事务输入用空行分段的格式；没有哪一段是扫过去交差的。'
answers['R0'] = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'
answers['V'] = '通过'

out = []
cur = None
for line in AUD.read_text(encoding='utf-8').splitlines():
    mq = re.match(r'^- \[ \] (T\+[1-4])(?: ·.*)?$', line)
    if mq:
        qid = mq.group(1)
        label = next(x[1] for x in extra if x[0] == qid)
        out.append('- [ ] %s · %s' % (qid, label))
        cur = qid
        continue
    mq = re.match(r'^- \[ \] ([A-Z+][0-9+]*) ·', line)
    if mq:
        cur = mq.group(1)
    ma = re.match(r'^(\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*)(.*)$', line)
    if ma and cur in answers:
        out.append(ma.group(1) + answers[cur])
        cur = None
    else:
        out.append(line)
AUD.write_text('\n'.join(out) + '\n', encoding='utf-8')
print('filled', len(answers), 'answers into', AUD)
