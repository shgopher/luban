from pathlib import Path
import re

AUDIT = Path('/Users/shgopher/Desktop/family/luban/.audit/24.4-TCC-首读-2026-12-13.md')
ans = {}

ans['R0'] = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'

ans.update({
 'B1':'秒杀超时场景立起问题，一句话合同、前置、不解决什么和路线图依次落地',
 'B2':'把行锁换成 frozen 预留，配三阶段图、GORM 桥和 SQL 关键字台阶',
 'B3':'三阶段动作、技术性失败与业务性失败的分界，以及 2PC/XA 的取舍',
 'B4':'空回滚的定义、为什么返回成功、CANCELLED 栅栏 SQL 和三类成因',
 'B5':'幂等与悬挂两条时间线：CAS 条件更新、状态机图、迟到 Try 的空执行',
 'B6':'事务控制表 DDL、主键与类型解释、同库同事务和协调者状态机',
 'B7':'map 原理版的目的、手算表与五组输入输出的一一对账',
 'B8':'Go 核心两段代码的意图、真实回显与手算 700/0 的闭合',
 'B9':'MySQL 版本与 CHECK 约束、正常路径与重复 Confirm 的真实 ROW_COUNT 回显',
 'B10':'空回滚/悬挂回显、两条真实 ERROR、ROLLBACK 可退与实验边界',
 'B11':'分支表 DDL、GORM 桥、重跑顺序与 ROW_COUNT=0 的判读',
 'B12':'QPS 乘冻结窗口算出在途库存，并给出选型表和我的判断',
 'B13':'反模式处置、关联路标、自检开头与末题问题依次收束',
 'B14':'末题答案把乱序事故导向告警与人工，不自动修账',
})

ans.update({
 'T1':'ok · 判据：L11 标题点名，L68 写「Try 根本没成功，Cancel 却到了」并给出处理',
 'T2':'ok · 判据：L11 标题点名，L101 写「Cancel 已经写完 CANCELLED，迟到的 Try 才到」',
 'T3':'ok · 判据：L21 写「要么都成功，要么都退回原样」，回滚就是把改动退回原样',
 'T4':'ok · 判据：L19 用秒杀超时的具体场景解释库存为何被冻结且没人释放',
 'T5':'ok · 判据：L21 写 GORM 的 db.Transaction 管一个库里的记录全做或全不做',
 'T6':'ok · 判据：L21 的 ns 只是 db.Transaction 里的连续字母，正文把它当 Go 标识符展示',
 'T7':'ok · 判据：L21 写「这一段数据库操作要么都成功，要么都退回原样」解释本地事务',
 'T8':'ok · 判据：L25 说一条 CANCELLED 记录同时处理空回滚和悬挂，L82 说明它只当作废栅栏',
 'T9':'ok · 判据：L31-L35 用 frozen/available、三阶段图和状态值回答「做什么」',
 'T10':'ok · 判据：L31 写 account 表里 user = alice 的那一行就是账户记录',
 'T11':'ok · 判据：L31 写 available 是还能用的数量，frozen 是已冻结的数量',
 'T12':'ok · 判据：L35 写 Confirm 后状态变成 CONFIRMED，冻结归零',
 'T13':'ok · 判据：L35 写 TRIED/CONFIRMED/CANCELLED 是状态列里约定好的字符串',
 'T14':'ok · 判据：L44 写「UPDATE ... SET 读作更新……设置成」',
 'T15':'ok · 判据：L44 直接解释 UPDATE ... SET 的读法与作用',
 'T16':'ok · 判据：L44 写 WHERE 后面的条件是只有满足的行才改',
 'T17':'ok · 判据：L54 写 += 是原来的值加上右边的数，L50 给出冻结 100 的业务含义',
 'T18':'ok · 判据：L54 写 -= 是原来的值减去右边的数，L51 说明 Confirm 同时改余额和冻结',
 'T19':'ok · 判据：L52 与 L54 一起说明 Cancel 把 frozen 减回去、不碰已落账的余额',
 'T20':'ok · 判据：L68 写「500 ms（毫秒，1000 ms 等于 1 秒）」，给了具体换算',
 'T21':'ok · 判据：L74 写「如果主键撞了，就什么也不改直接通过」解释 ON DUPLICATE KEY UPDATE',
 'T22':'ok · 判据：L82 写 amount 来自 Cancel 请求，此刻只当作废栅栏不参与加钱',
 'T23':'ok · 判据：L86 写「同一个操作执行一次和执行多次，最终状态一样」',
 'T24':'ok · 判据：L88 写 CAS（Compare-And-Swap，比较后交换），只有当前状态还是 TRIED 才推进',
 'T25':'ok · 判据：L97 写只有 affected rows = 1 的那一方才允许改 account 表',
 'T26':'ok · 判据：L97 说明 confirm_repeat_rows = 0 表示活已干完；L243 是 SQL 别名，L257 解释 ROW_COUNT',
 'T27':'ok · 判据：L101 定义迟到 Try 出现在 Cancel 写 CANCELLED 之后，L103 给出空执行处理',
 'T28':'ok · 判据：L107 写 NOT EXISTS 读作不存在这样的行，并把检查塞进同一条 SQL',
 'T29':'ok · 判据：L107 写 EXISTS 是 SQL 里「存在这样的行」的判断，NOT EXISTS 取反',
 'T30':'ok · 判据：L138 写 WHERE status = TRIED 让状态推进只能赢一次',
 'T31':'ok · 判据：L138 写 BIGINT 是大整数',
 'T32':'ok · 判据：L138 写 NOT NULL 表示这一列不能空着',
 'T33':'ok · 判据：L140 写四个状态依次表示正在试、正在确认、正在取消、已结束',
 'T34':'ok · 判据：L140 写 CANCELLING 表示正在取消，是全局事务表的中间状态',
 'T35':'ok · 判据：L146 写 tx1 Try 100 后是 900/100，Confirm 后是 900/0',
 'T36':'ok · 判据：L146 写 tx3 Cancel 先到、Try 后到，读到栅栏也不动余额',
 'T37':'ok · 判据：L156 写 go run . 是直接编译并运行当前目录的命令',
 'T38':'ok · 判据：L191 的链接指向 tools/examples/24.4-tcc 的 README，那里写清跑法和回显',
 'T39':'ok · 判据：L216 写 mysql:8.0.46 是版本钉死的镜像，镜像内版本 8.0.46-1.el9',
 'T40':'ok · 判据：L216 写 CHECK（检查约束）是写入前先校验条件的规则，L223 给出 frozen >= 0 实例',
 'T41':'ok · 判据：L223 说明建表 SQL 全文在 production/setup.sql，L296-L306 列出分支表 DDL',
 'T42':'ok · 判据：L223 写 REPEATABLE-READ 是这次 MySQL 的事务隔离级别，表示同事务多次读到同样的行',
 'T43':'ok · 判据：L234 写 START TRANSACTION 是下面几条 SQL 算一组',
 'T44':'ok · 判据：L234 指向 raw/remote-mysql-2026-12-13.txt，L236-L257 是其中 S1/S2 的真实回显',
 'T45':'ok · 判据：L234 写 COMMIT 是让这一组 SQL 一起生效',
 'T46':'ok · 判据：L259 写迟到 Try 的 UPDATE 被 NOT EXISTS 条件挡住，L267 给出 late_try_rows=0',
 'T47':'ok · 判据：L278 写 ERROR 1062 来自重复插入同一主键，L281 是完整真实文本',
 'T48':'ok · 判据：L278 与 L281 把 ERROR 作为数据库报错码展示并解释来源',
 'T49':'ok · 判据：L285 写 S6 把本节唯一实验行复位到 1000/0，便于重跑',
 'T50':'ok · 判据：L294 写 IF NOT EXISTS 是「表已经在就跳过」',
 'T51':'ok · 判据：L294 写 DEFAULT CURRENT_TIMESTAMP 表示插入时自动填当前时间',
 'T52':'ok · 判据：L294 写 ENGINE=InnoDB 指定 MySQL 支持事务的存储引擎',
 'T53':'ok · 判据：L294 解释 DEFAULT CURRENT_TIMESTAMP 时说明 DEFAULT 是缺省值',
 'T54':'ok · 判据：L308 写 tx.Exec(sql, args...) 把 SQL 原样交给数据库执行，参数仍用 ? 传',
 'T55':'ok · 判据：L310 写 setup.sql 只把 alice 这一行复位到 1000/0',
 'T56':'ok · 判据：L310 写按顺序执行 scenarios.sql、failures-rerun.sql 可得到同样回显',
 'T57':'ok · 判据：L316 标题点名，L318 用 QPS × 0.2 秒算出约 200 件在途库存',
 'T58':'ok · 判据：L318 写「QPS 是每秒请求数，Queries Per Second 的缩写」',
 'T59':'ok · 判据：L322 用「能不能改造参与方、能不能接受中间态可见」两条判据回答何时用',
 'T60':'ok · 判据：L343 在括号里写「同一请求只处理一次」并给出条件更新作为处理办法',
})

ans.update({
 'T+1':'ok · 判据：L31 给小写英文 frozen 的定义：已冻结的数量，与 available 配对出现',
 'T+2':'ok · 判据：L118 给中文生造词「栅栏」的定义：CANCELLED 记录既证明没东西可退，也挡住迟到 Try',
 'T+3':'ok · 判据：L46 给过程动词「冲正」的定义：保留原流水并写一笔反向记录',
})

ans.update({
 'S1':'有叙述（首句：「典型场景：晚上八点秒杀，用户同时扣库存和扣余额。」）',
 'S2':'有叙述（首句：「TCC 把一次跨服务交易拆成 Try（先冻结）、Confirm（真扣）和 Cancel（退回）三步」）',
 'S3':'有叙述（首句：「典型场景：晚上八点秒杀，用户同时扣库存和扣余额。」）',
 'S4':'有叙述（首句：「先把几个词说准。」）',
 'S5':'有叙述（首句：「空回滚说的是：Try 根本没成功，Cancel 却到了。」）',
 'S6':'有叙述（首句：「幂等（idempotent）的意思是：同一个操作执行一次和执行多次，最终状态一样。」）',
 'S7':'有叙述（首句：「悬挂是空回滚的另一半：Cancel 已经写完 CANCELLED，迟到的 Try 才到。」）',
 'S8':'有叙述（首句：「前面反复提到分支记录，现在把它摊开。」）',
 'S9':'有叙述（首句：「原理版故意用两个 Go map：一个装用户余额，一个装分支状态。」）',
 'S10':'有叙述（首句：「原理版讲的是状态」）',
 'S11':'有叙述（首句：「QPS 是每秒请求数」）',
 'S12':'有叙述（首句：「选型的判据不是」）',
 'S13':'有叙述（首句：「下面这些写法在评审里经常出现。」）',
 'S14':'有叙述（首句：「主线到这里已经闭合：先冻结、再推进、用状态挡住乱序。」）',
 'S15':'有叙述（首句：「下面五题考的是判断，不是背定义。」）',
 'S16':'有叙述（首句：「VARCHAR(64) 是最多 64 个字符的文字，BIGINT 是大整数，PRIMARY KEY 是主键」）',
 'S17':'有叙述（首句：「不应该。这是指令乱序或记录被改的信号，自动修会把一次记录事故变成资金事故」）',
 'S18':'有叙述（首句：「SET 后面写要改成什么，AND 表示两个条件都要满足。」）',
 'S19':'有叙述（首句：「挡住它的办法只有一条：Try 在执行冻结之前，先读那一行。」）',
})

ans['C1'] = '删掉阶段动作表、手算表、选型表和反模式表后，正文仍沿 L21-L24、L68-L84、L86-L107、L216-L315 的段落讲通；只有反模式表的处置列要回到正文每行去找，但正文都已写明。'
ans['C2'] = 'TCC 就是先冻结、再确认或退回，冻结期间别人看到的是可用变少。空回滚让 Cancel 写下 CANCELLED 并返回成功，幂等让重复 Confirm 的条件更新返回 0 行。悬挂靠迟到的 Try 先读 CANCELLED 栅栏，资源就不会被永久冻住。'
ans['C3'] = '本轮从 P2 逐批读到 P106，每批都留了读毕；最费劲的是 P76-P79，因为 DDL、GORM 桥和重跑说明挤在一起，我回看 L294-L310 才把「建表」与「复跑」分清。'
ans['V'] = '通过'

lines = AUDIT.read_text(encoding='utf-8').splitlines()
cur = None
out = []
for line in lines:
    m = re.match(r'^- \[[ xX]\]\s*((?:T\+|T|S|B|C|R)\d+|V)\s*·', line)
    if m:
        cur = m.group(1)
        out.append(line)
        continue
    m2 = re.match(r'^(\s*▸\s*)(答|朗读|读毕|判定)([:：])\s*(.*)$', line)
    if m2 and cur:
        if cur not in ans:
            raise SystemExit(f'missing answer for {cur}')
        out.append(f'{m2.group(1)}{m2.group(2)}{m2.group(3)}{ans[cur]}')
        cur = None
        continue
    out.append(line)

AUDIT.write_text('\n'.join(out) + '\n', encoding='utf-8')
print(f'filled {len(ans)} answers into {AUDIT}')
