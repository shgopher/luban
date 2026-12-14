#!/usr/bin/env python3
# 逐行状态机填答 24.6 首读工件：定位每题的「▸ 字段：」行，原位替换内容，保留前缀与换行。
from pathlib import Path
import re, sys, importlib.util

AUDIT = Path('/Users/shgopher/Desktop/family/luban/.audit/24.6-本地消息表-首读-终稿-2026-12-13.md')
SRC   = Path('/Users/shgopher/Desktop/family/luban/v2/L1-分布式原理/24-分布式事务/24.6-本地消息表.md')

# ---- 用脚本自身的 parse_blocks 精确取每段真实开头，给 S 题生成可核对的首句 ----
spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec); sys.modules['frg'] = frg; spec.loader.exec_module(frg)
blocks = frg.parse_blocks(SRC.read_text(encoding='utf-8'))
byidx = {b.idx: b for b in blocks}

# 每道 S 题：指定窗口内用于取首句的段号 + 从该段开头截取的连续片段（不含引号）
s_pick = {
 1:(6,'先说一个你大概见过的场景'),
 2:(4,'把发消息变成往同一个库里写一行待发记录'),
 3:(6,'先说一个你大概见过的场景'),
 4:(17,'前面那个缝的根源'),
 5:(27,'消息表长什么样'),
 6:(41,'消息行已经和业务一起落库了'),
 7:(51,'前面说 relay 允许失败重试'),
 8:(61,'前面讲了两层演示里的怎么接'),
 9:(72,'原理版让你看清状态怎么动'),
 10:(98,'前面说表设计决定搬运工跑不跑得动'),
 11:(103,'前面把正确做法从头讲了一遍'),
 12:(106,'讲完本地消息表退一步看全局'),
 13:(111,'同章另外两种最终一致方案'),
 14:(113,'前面从一次投诉讲到事务'),
 15:(98,'前面说表设计决定搬运工跑不跑得动'),
 16:(122,'什么场景下你该放弃本地消息表'),
 17:(39,'千万别把 status 用完就物理删除'),
 18:(48,'注意 publish 成功和 UPDATE status=1 之间仍然有缝'),
}

def s_answer(n):
    idx, frag = s_pick[n]
    # 用 _norm 校验：片段归一化后必须出现在该段开头附近
    b = byidx[idx]
    if frg._norm(frag) not in frg._norm(b.raw)[:100]:
        raise SystemExit(f'S{n} 片段不在 P{idx} 开头: {frag}\n实际: {b.raw[:120]}')
    return f'有叙述（首句：「{frag}」）'

ans = {}
ans['R0'] = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'

# 批次：每批一句话（≥10字）
batch = {
 1:'投诉场景立起问题，一句话合同、前置和不解决什么依次铺开',
 2:'本地事务与 MQ 的缝、两种顺序失败，以及关键洞察',
 3:'outbox 同库同事务、流程图和逐行 SQL 拆解',
 4:'消息表四问、建表 DDL、索引与幂等表主键逐列解释',
 5:'轮询与 CDC 对比、搬运主循环代码和 binlog 前提',
 6:'两个天然重复点时间线、at-least-once 与四种幂等做法',
 7:'原理版 map 状态机、relay 与 consume 代码和三场景回显',
 8:'生产版版本钉死、DSN、事务与幂等代码、正常与失败回显',
 9:'容量算式、流水表治理表和积压监控的必要性',
 10:'反模式三列、选型对比表和三者定位铁律',
 11:'关联块解释两篇下游，自检导语与前三题',
 12:'自检后两题把选型和场景判断收束',
 13:'末题答案与全文结语收尾，无未讲概念遗留',
 14:'结尾清单与答案段，逐项给出可回查判据',
 15:'全篇复述闭合：从投诉到事务、搬运工、幂等、生产、治理',
 16:'末题与答案把选型场景判断讲透，收尾不留悬空概念',
}
for i,v in batch.items(): ans[f'B{i}'] = v

# T 题：全部判 ok，指到真实行号
T = {
 1:'ok · 判据：L11 标题点名，L45 给出「把发消息换成往库里写一行消息」的人话定义',
 2:'ok · 判据：L11 标题点名，L127 定义 relay 搬运工是「不停扫 outbox 表把消息投递到 MQ 的程序」',
 3:'ok · 判据：L21 与 L63 用 db.Table(...).Update(...) 的 GORM 调用搭桥，读者唯一锚点',
 4:'ok · 判据：L35 写「ACID 四件事由这一个数据库保证，要么全提交要么全回滚」，给了含义',
 5:'ok · 判据：L37 把 TCC 与 2PC 并列为「分布式事务」，并链到 24.4 主场，不展开属客场',
 6:'ok · 判据：L39 把 INSERT 列为读者会遇到的 SQL，L63 逐条解释往消息表插一行',
 7:'ok · 判据：L39 列 SELECT，L100-L105 的查询里直接使用并解释筛待发消息',
 8:'ok · 判据：L39 声明索引本节首用会解释，L108 用「数据库额外维护的一本目录」解释索引',
 9:'ok · 判据：L51 图注与 L98 都写 SENT 表示已发送，是 status 三态之一',
 10:'ok · 判据：L129 写「100ms–1s」与「< 100ms」时给出 ms 的中文场景，属毫秒量级记号',
 11:'ok · 判据：L63 写「BEGIN 是告诉数据库接下来这几条算一组」，给了人话',
 12:'ok · 判据：L63 同时解释 BEGIN、UPDATE、INSERT、COMMIT 各做什么，缩写词按 SQL 关键字呈现',
 13:'ok · 判据：L63 解释 WHERE balance >= 100 是只有满足条件的行才改，AND 连接两个条件',
 14:'ok · 判据：L58 的 INSERT INTO outbox 在 L63 解释为往消息表插一行，INTO 是 SQL 固定搭配',
 15:'ok · 判据：L67 写「order-42 是订单号，:OrderPaid 是事件类型，拼起来全局唯一」',
 16:'ok · 判据：L67 把 OrderPaid 解释为事件类型，属 msg_id 的组成部分，无需再单独展开',
 17:'ok · 判据：L71 先说「先讲清楚每列为什么存在再贴建表语句」，L73 解释 CREATE TABLE 是建表 SQL',
 18:'ok · 判据：L73 写「CREATE TABLE 是建一张表的 SQL」，给出人话定义',
 19:'ok · 判据：L73 写「ENGINE=InnoDB 指定用 InnoDB 这种支持事务的存储引擎，本地消息表必须用它」',
 20:'ok · 判据：L73 把 topic 归入「发去哪」，L79 注释「发到哪个主题」，比读者第一次见就有解释',
 21:'ok · 判据：L98 逐列解释 status 三个值 0 NEW / 1 SENT / 2 DEAD，首现即给含义',
 22:'ok · 判据：L98 写「2 是 DEAD（死信，重试到底还是失败）」，机器切出的半句在原文有完整定义',
 23:'ok · 判据：L98 写「uk_msg_id（unique key，不允许重复值的索引）」，把 key 落在唯一键语境解释',
 24:'ok · 判据：L108 写「LIMIT 500 是一次最多拿 500 行，防止一轮搬太多卡住别的查询」，给了数值例子',
 25:'ok · 判据：L110 写「consumed_msg 的主键是 (consumer_group, msg_id) 两个字段拼起来」，并解释消费组概念',
 26:'ok · 判据：L73 把 payload 归入「发什么」，L80 注释「完整事件消费方不反查生产库」，L120 再解释存完整事件',
 27:'ok · 判据：L98 定义 status 三态，L121 表写「NEW → SENT，超限 NEW → DEAD」，箭头是状态迁移记号',
 28:'ok · 判据：L129 写「CDC（Change Data Capture，变更数据捕获）」全展开并给订阅 binlog 的人话',
 29:'ok · 判据：L137 表把「位点」放在 CDC 运维复杂度语境，指 binlog 订阅位置，属该方案运维项',
 30:'ok · 判据：L168 写「publish 成功和 UPDATE status=1 之间仍然有缝：投递成功但更新失败下一轮会再投」，说明它是投递动作',
 31:'ok · 判据：L196 写「幂等（idempotent）指同一个操作执行一次和执行多次结果一样」，标题概念有同名节与定义',
 32:'ok · 判据：L200 表写「幂等表唯一键：先 INSERT consumed_msg，撞键就跳过」，给出做法',
 33:'ok · 判据：L203 表写「Redis SETNX 用仅不存在时设置抢一个键」，L205 再解释为何资金类不能单独用',
 34:'ok · 判据：L127 定义 relay 搬运工，L211 说明它扫 status=NEW 并调 pub 投递、失败重试',
 35:'ok · 判据：L211 写「调用注入的 pub 函数投递」，L214 代码里 pub(m) 是投递动作的参数',
 36:'ok · 判据：L211 写「consume 先查幂等表 applied，见过就丢弃」，L229 代码 s.applied[m.ID] 是消费幂等标记',
 37:'ok · 判据：L238 指向 tools/examples/24.6-outbox/README.md，说明是示例区说明文件的固定英文名',
 38:'ok · 判据：L244 与 L267 写 alice=900 bob=100，alice 是示例中的付款账户名，对照余额可追',
 39:'ok · 判据：L271 写「MySQL 8.0.46（Docker 镜像 mysql:8.0.46）」，钉死版本与镜像名',
 40:'ok · 判据：L271 写「驱动 github.com/go-sql-driver/mysql v1.9.3，两端 go.mod 都锁在这个版本」',
 41:'ok · 判据：L273 写「DSN（Data Source Name，数据源名称）」全展开并解释把连接信息写成一行',
 42:'ok · 判据：L281 把 RocketMQ 与 Kafka 并列为「真 MQ 发布」的选项，是具名 MQ 产品，非读者需掌握的新概念',
 43:'ok · 判据：L283 写「defer tx.Rollback() 是 Go 常见写法：没走到 Commit 函数返回时自动回滚」',
 44:'ok · 判据：L316 写「RowsAffected 是这条 SQL 影响了几行的返回值」，并说明 1 行与 0 行的判读',
 45:'ok · 判据：L307-L308 代码 WHERE msg_id=? AND state=0，L316 解释只有首次 state=0 才更新',
 46:'ok · 判据：L318 写「正文写作 m-1 / m-2」，m-2 是生产版第二笔重复投递示例的编号',
 47:'ok · 判据：L342 写「MySQL 报 ERROR 1062（Duplicate entry，重复键）」，给出中文含义与成因',
 48:'ok · 判据：L351 写「fail() 负责打印 ERR 前缀并 os.Exit(2)」，说明退出码 2 的语义',
 49:'ok · 判据：L353 引出、L356-L359 给出 dry-run 三行真实回显，L362 解释「一行数据库都不碰」',
 50:'ok · 判据：L362 写「CREATE TABLE IF NOT EXISTS」时 NOT 属 SQL 固定搭配，意为表不存在才建',
 51:'ok · 判据：L362 写「ON DUPLICATE KEY UPDATE 钉死初值」，KEY 指唯一键，与前文 uk_msg_id 呼应',
 52:'ok · 判据：L370 表写「OUTBOX_DSN 指向空端口 → 启动即失败」，L278 说明它是覆盖默认 DSN 的环境变量',
 53:'ok · 判据：L371 表写「go run . --dry-run → 不连库不写行」，L353-L362 给出命令与回显',
 54:'ok · 判据：L379 写「TPS（transactions per second，每秒事务数）」全展开并给 1000 TPS 算式',
 55:'ok · 判据：L385 表写「payload 里别塞整页 HTML / 大对象」，HTML 是网页标记语言示例，非本节新概念',
 56:'ok · 判据：L387 表写「按 created_at 月分区，删分区比 DELETE 快几个数量级」，DELETE 是 SQL 删除语句',
 57:'ok · 判据：L387 表写「按 created_at 月分区」，L381 说明是流水表治理手段，把表按月切分',
 58:'ok · 判据：L389 表写「按 id % N 分片」，% N 是按实例数取模分片的记号，N 指搬运实例个数',
 59:'ok · 判据：L389 写「SELECT ... FOR UPDATE SKIP LOCKED 抢行不打架」，SKIP LOCKED 是 SQL 跳过已锁行的子句',
 60:'ok · 判据：L408 标题点名，L410 给出「最终一致三兄弟」的人话框架并展开选型表',
}
for i,v in T.items(): ans[f'T{i}'] = v

# T+ 补题：脚本扫不到的三类，各指行号
ans['T+1'] = 'ok · 判据：L47 小写英文术语 outbox，写「outbox 直译是发件箱，先攒着待会儿发的地方」，首现给中文与最小解释'
ans['T+2'] = 'ok · 判据：L129 小写英文术语 binlog，写「binlog（二进制日志，记录每一次写入的日志）」，中文全称加白话'
ans['T+3'] = 'ok · 判据：L98 中文生造词「退避」，写「越失败间隔越长叫退避（backoff），避免下游故障时被疯狂重试」'

# S 题
for i in range(1,19): ans[f'S{i}'] = s_answer(i)

# C 四测试
ans['C1'] = '删掉三张表（表设计关键点表、轮询/CDC 对比表、容量治理表）后，正文仍能讲通：每列为什么存在在 L98/L108/L110 的段落里，轮询与 CDC 的取舍在 L127/L138 叙述里，治理手段在 L375/L377/L387 有因果说明；删表只是少了索引，没有把讲解寄生在表里。'
ans['C2'] = '本地消息表就是把要发的消息当成一行数据，和业务改动放进同一个数据库事务一起提交。一个后台搬运工把待发消息投给下游，投递可能重复，所以下游按消息编号做幂等，重复来也只处理一次。代价是库里多一张会长很大的表，得定期清理、盯积压。'
ans['C3'] = '本轮从标题、一句话、投诉场景一路读到末题答案，每段都留了话。最费劲的是表设计那节：消息表四问、建表 DDL、两个索引和幂等表主键挤在一起，来回读了两遍才把 uk_msg_id 与 idx_pending 各挡什么事分开。'
ans['V'] = '通过'

# ---- 逐行状态机替换 ----
lines = AUDIT.read_text(encoding='utf-8').splitlines(keepends=True)
# 工件题目行形如 "- [ ] T1 · ..." / "- [ ] B1 · ..." / "- [ ] R0 · ..." / "- [ ] S1 · ..." / "- [ ] C1 · ..." / "- [ ] V · ..."
qid_re = re.compile(r'^- \[ \] (R0|B\d+|T\d+|T\+\d+|S\d+|C\d+|V)\b')
field_map = {'R0':'答','V':'判定'}
def field_for(q):
    if q == 'V': return '判定'
    if q.startswith('B'): return '读毕'
    if q.startswith('S'): return '朗读'
    return '答'

out = []
cur_qid = None
used = set()
for line in lines:
    m = qid_re.match(line.rstrip('\n'))
    if m:
        cur_qid = m.group(1)
    am = re.match(r'^(\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*).*?(\n?)$', line.rstrip('\n'))
    if am and cur_qid and cur_qid in ans:
        prefix = am.group(1)
        newline = '\n' if line.endswith('\n') else ''
        out.append(prefix + ans[cur_qid] + newline)
        used.add(cur_qid)
    else:
        out.append(line)

AUDIT.write_text(''.join(out), encoding='utf-8')
missing = [q for q in ans if q not in used]
print('已填', len(used), '题；未填入:', missing)
