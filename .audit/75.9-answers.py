import sys
from pathlib import Path
sys.path.insert(0, ".audit")
from _frg_answers import build
SRC = Path("v2/L4-组件与技术/75-供应链与物流架构/75.9-末端配送与调度.md")
ART = Path(".audit/75.9-末端配送与调度-首读-2026-12-19.md")
lines = SRC.read_text().splitlines()
def L(snip, why):
    for i, l in enumerate(lines, 1):
        if snip in l: return f"ok · 判据：L{i} {why}"
    raise SystemExit("missing: " + snip)
overrides = {
 "末端配送与调度": L("## 一句话", "L15 一句话给出定义与五件事；L17 起开篇故事展开"),
 "时间窗与时效承诺": L("## 时间窗与时效承诺：ETA 是算出来的", "该节解释时间窗、ETA 三段算法并给 Go 代码"),
 "派单与合单调度": L("## 派单与合单调度：按截止时间排序", "该节解释截止升序 + 插入式试插并给代码"),
 "assign_order": L("生产版 `assign_order` 的四道关就按这个顺序写", "L174 起给出四道关 SQL 与回显拦截原文"),
 "rider_offline": L("生产版 `rider_offline` 把这个动作做成一个函数", "L238 起给出下线回池 SQL 与回显返回 2 单"),
 "rider_workload": L("骑手工作台 `rider_workload`", "L258 解释 rider_workload 用 lag 窗口函数算路线里程"),
 "PostgreSQL": L("PostgreSQL（一款开源关系数据库）", "L29 给 PostgreSQL 白话定义；L250 起生产版详述"),
 "分钟的订单": L("## 开篇：一张超时 5.8 分钟的订单", "L17 开篇标题与 L19-25 的故事解释这张超时 5.8 分钟的订单"),
 "struct": L("`struct`、切片", "L29 列出读前只需 Go 基本语法；L43 用 struct 声明 Order/Rider"),
 "先对齐几个词": L("## 先对齐几个词", "L31 起八个词条各给定义、最小例子、不是什么"),
 "O7": L("`O7` 的时间窗是 `[5,25]`", "L35 给 O7 时间窗与 9.2 分钟 ETA 的例子；L104 讲它为何超时 5.8 分钟"),
 "online": L("落成一个状态 `online`/`offline`", "L51 说明 online/offline 状态含义；L174 起校验拦截"),
 "R1~R4": L("`R1~R4` 在线，`R5` 请假", "L51 说明 R1~R4 在线 R5 离线的排班例子"),
 "pending": L("退回待派状态（`pending`）", "L55 说明 pending 是待派状态；L240 回池改回 pending"),
 "R2": L("`R2` 请假下线，名下 O6、O7 两单回池", "L55 举 R2 请假回池的例子；L252 给回显 2 单"),
 "ns": L("unique_violation", "T16 记号切自 violation：L226 说明重复插入被 unique_violation 拦"),
 "reassign_order('O8','R1')": L("`reassign_order('O8','R1')` 被拦超容量", "L65 与 L248 说明被拦超容量且原分配保持 R3"),
 "R3": L("查分配表 `O8` 仍在 `R3`", "L65 说明改派失败 O8 仍在 R3；L248 回显复核"),
 "常见误区": L("## 五个常见误区", "L67 起逐句列五条误区并给对照表"),
 "站点在哪": L("## 站点与配送网格：站点在哪、网格怎么拆", "L83 该节解释站点与网格拆法与半径估算"),
 "不是拍出来": L("## 时间窗与时效承诺：ETA 是算出来的，不是拍出来的", "L121 该节给 evalRoute 代码与 ETA 三段算法"),
 "t=0": L("从 `(0,0)`、`t=0` 出发", "L125 说明 evalRoute 从站点 t=0 起逐单累加"),
 "> winEnd + 1e-9": L("`> winEnd + 1e-9`", "L137 解释用 > winEnd+1e-9 避免浮点误差误判超时"),
 "O1": L("`O1` 距站点 2.80 公里", "L139 给出 O1 距站点 2.80 公里 ETA 11.4 分钟"),
 "order_eta(p_rider, p_order)": L("`order_eta(p_rider, p_order)` 用 plpgsql", "L139 说明 order_eta 按 seq 遍历累加并把待派单接末尾算 ETA"),
 "win_start": L("`win_start` 是商家备货完成", "L141 解释 win_start 含义与时间窗上下界"),
 "capacity_box": L("`capacity_box`（一趟最多几箱）", "L145 说明 capacity_box 是骑手一趟容量上限"),
 "O1→R1": L("`O1→R1`（ETA 11.4）", "L190 回显第 2 段三单通过含 O1→R1 ETA 11.4"),
 "O3→R1": L("`O3→R1`（39.3）", "L190 回显第 2 段 O3→R1 ETA 39.3 通过"),
 "assign_order('O6','R1')": L("`assign_order('O6','R1')` 被拦「超容量", "L190 引 O6→R1 被拦超容量原文"),
 "按截止时间排序": L("## 派单与合单调度：按截止时间排序", "L196 该节解释按 WinEnd 升序排序与插入式试插"),
 "dispatchOptimized": L("原理版的 `dispatchOptimized`", "L198 说明 dispatchOptimized 是插入式贪心并给四步"),
 "WinEnd": L("所有待派订单按 `WinEnd` 升序排好", "L200 说明按 WinEnd 升序排单"),
 "骑手请假": L("## 异常改派与回池：骑手请假", "L232 该节讲请假下线、取消、改派三类异常"),
 "换人": L("骑手接了但需要换人", "L234 说明换人属三类异常之一，改派要回滚保原分配"),
 "rider_offline('R2')": L("`rider_offline('R2')` 返回回池 2 单", "L252 回显回池 2 单（O6、O7），重派 1|1"),
 "重放": L("回池重派不是重放原计划", "L252 说明回池重派按当下运力重新算，不是重放原计划"),
 "p_to": L("调 `assign_order` 去派给 `p_to`", "L254 说明 reassign_order 把订单派给目标参数 p_to，失败回滚"),
 "事务": L("子事务整笔回滚", "L254 说明子事务失败整笔回滚恢复原分配"),
 "assigned": L("已经 `assigned` 的订单不会被它重排", "L256 说明 assigned 订单不参与 dispatch_orders，避免 ETA 变动"),
 "active[i%len(active)]": L("`active[i%len(active)]` 轮流分", "L264 说明朴素派单轮询分单代码"),
 "R2: O2, O6": L("`R2: O2, O6`", "L264 回显朴素派单 R2 路线 O2、O6"),
 "R4: O4, O8": L("`R4: O4, O8`", "L264 回显朴素派单 R4 路线 O4、O8"),
 "四道关与回池": L("## 生产版：PostgreSQL 16 的四道关与回池", "L250 起生产版讲四道关 SQL 与回池函数"),
 "rider": L("`rider`（骑手、状态、容量）", "L251 列出 rider 表字段职责"),
 "delivered": L("`pending`/`assigned`/`delivered`/`transferred`", "L251 列出订单四种状态含义"),
 "assignment": L("`assignment`（**主键 `order_id`**", "L251 说明 assignment 主键与 UNIQUE 约束"),
 "UNIQUE(rider_id, seq)": L("`UNIQUE(rider_id, seq)`", "L251 说明该唯一约束保证同一骑手路线序号不重"),
 "assignment_naive": L("反例对照表 `assignment_naive`", "L251 与 L225 说明无约束对照表 6 单 10 箱照收"),
 "UNIQUE": L("`UNIQUE(rider_id, seq)`", "L251 说明 UNIQUE 约束的作用"),
 "dispatch_orders(p_station)": L("`dispatch_orders(p_station)` 的逻辑是", "L253 说明批量派单按截止升序、试派、接不住转第三方"),
 "PERFORM assign_order(...)": L("`PERFORM assign_order(...)`（`PERFORM` 是 plpgsql", "L253 给 PERFORM 的白话定义与用途"),
 "PERFORM": L("`PERFORM` 是 plpgsql 里", "L253 说明 PERFORM 是 plpgsql 调用函数不取返回值的写法"),
 "lag(x,1,0)": L("`lag(x,1,0)` 取同一骑手上一站的 x 坐标", "L258 给 lag 窗口函数白话与默认值 0 的解释"),
 "pg_advisory_lock": L("`pg_advisory_lock`", "L260 说明用 pg_advisory_lock 站级锁串行化批量派单"),
 "max(seq)+1": L("`max(seq)+1` 追加", "L260 说明 seq 用 max+1 追加、未实现中间插入重排"),
 "UPDATE": L("UPDATE delivery_order d SET status = 'pending'", "L240 说明 rider_offline 用 UPDATE 把订单改回 pending"),
 "eta = max(t + 3, winStart)": L("eta = max(t + 3, winStart)", "L278 反模式表给出早到等待必须计入 t 的公式"),
 "rider_id": L("「改派就是把 rider_id 一改了事」", "L63 误区五与 L254 说明改派不能只改 rider_id，要校验回滚"),
 "去重": "ok · 判据：L65 说明改派失败原分配保持不变，L251 用主键与 UNIQUE 保证一张单只属一个骑手（去重）",
}
batches = {
"B1":"开篇故事：8 单按订单号轮询派给 4 名骑手，每人 2 单没人超载，但 O7 被 R3 送成 30.8 分钟超时 5.8 分钟；插入式调度 4 单 6 箱装满准点；另提单人只能接 4 单与骑手请假回池两情形；边界：干线归 75.4、选仓归 75.2、逆向归 75.5；读前须知。",
"B2":"先对齐几个词：站点与配送网格、时间窗、时效承诺与 ETA、骑手运力与容量、排班与在线状态、派单/合单/插入式调度、回池与转第三方、改派。",
"B3":"五个常见误区逐句拆（平均分公平、骑手多送得多、时间窗是参考、请假删单、改派只改字段），并给误区对照表。",
"B4":"误区对照表；进入站点与配送网格节：Order/Rider struct 定义、速度 0.333 公里/分钟与 4.12 公里最远单、网格半径算法、网格看两个数字、站点归属边界。",
"B5":"时间窗与时效承诺节：evalRoute 三段算法代码、早到等待要计入 t、late 用 > winEnd+1e-9、O7/O1/O3 的 ETA 回显、order_eta 说明、时间窗与承诺关系与 ETA 缓冲。",
"B6":"骑手运力与排班节：四道关顺序与 SQL、回显第 2 段四道关拦截原文、排班表与实时状态分开、容量是一趟的容量要回站取货。",
"B7":"派单与合单调度节：截止升序 + 插入式试插四步与 Go 代码、为什么按截止排序/为什么插入、原理版朴素 vs 优化数字对比（1 超时/31.8 公里 vs 0 超时/34.4 公里）、里程变长不是算错、贪心非全局最优。",
"B8":"异常改派与回池节：原理版 R2 下线 3 单回池重派、rider_offline SQL 与回显 2 单、O7 为何转第三方、reassign_order 子事务回滚与 O8 仍 R3、回池与改派三条边界。",
"B9":"原理版节：朴素派单十行代码与回显、优化调度回显（R1 4 单、R2 3 单、R3 1 单、R4 空闲）、单人运力反例 4 转第三方、原理版四条局限。",
"B10":"生产版节前半：六张表与 assignment 主键/UNIQUE、assignment_naive 反例、dispatch_orders 逻辑与回显 5|0、全表 assigned 0 超时；后半 rider_workload 与 dispatch_log 11 条、三条边界（站级锁/路线缓存/seq 追加无插入重排）。",
"B11":"反模式表八条（轮询、只看距离、不验容量、ETA 不算等待、派给离线骑手、请假删单、改派只改字段、硬塞超载）与关联块四行。",
"B12":"自检五问：Q1 O7 超时 5.8 分钟、Q2 按截止升序与 O7 第一站、Q3 里程 34.4 vs 31.8、Q4 rider_offline 三步与 O7 转第三方、Q5 改派回滚 O8 仍 R3。",
}
extra_t = {
"T+1": L("站点与配送网格。** 站点是骑手取货", "补题 1：中文生造词「配送网格」——L33 给定义：把城市划成的小片区，一个网格归一个站点管"),
"T+2": L("回池与转第三方。** 回池是", "补题 2：中文生造词「回池」——L55 给定义：已派订单退回待派状态等待重分配"),
"T+3": L("插入式调度是「新单先按截止时间排好序", "补题 3：中文生造词「插入式调度」——L53 给定义并说明试插位置取里程增量最小"),
}
c_answers = {
"C1":"删掉三张表（误区对照、反模式、自检）正文仍讲得通：ETA 算法、容量与时间窗约束、插入式试插、回池与改派都在段落里先讲过并给代码；反模式表删掉后靠五个误区叙述仍能对上。",
"C2":"末端配送要先定站点和网格，每单有时间窗，ETA 按路线和服务时间一段段算出来。派单按截止时间排序、把单试插到每个骑手路线里，容量满了、ETA 超时就换人，谁都不接就转第三方。骑手请假或要换人时，先把名下的单回池，再重派，改派失败要保住原来的分配。",
"C3":"本轮从第 1 段读到第 95 段，没有跳读；最费劲的是第 79-81 段生产版：assign_order 四道关 SQL 与 dispatch_orders 的 EXCEPTION 块、子事务回滚，要对照 psql 回显反复读三遍。",
}
r0 = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
print("filled", build(SRC, ART, overrides, batches, extra_t, c_answers, r0))
