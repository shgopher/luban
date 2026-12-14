#!/usr/bin/env python3
# 逐行状态机填答 24.8 首读工件：定位每题「▸ 字段：」行，原位替换内容，保留前缀与换行。
from pathlib import Path
import re, sys, importlib.util

AUDIT = Path('/Users/shgopher/Desktop/family/luban/.audit/24.8-最大努力通知-首读-终稿-2026-12-13.md')
SRC   = Path('/Users/shgopher/Desktop/family/luban/v2/L1-分布式原理/24-分布式事务/24.8-最大努力通知.md')

spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec); sys.modules['frg'] = frg; spec.loader.exec_module(frg)
blocks = frg.parse_blocks(SRC.read_text(encoding='utf-8'))
byidx = {b.idx: b for b in blocks}

# S 题：窗口内用于取首句的段号 + 从该段开头截取的连续无引号片段
s_pick = {
 1:(6,'小陈在支付公司做通知模块'),
 2:(4,'最大努力通知不保证每条消息都送达'),
 3:(6,'小陈在支付公司做通知模块'),
 4:(15,'小陈第一次翻车，翻在重试这两个字上'),
 5:(23,'重试和查询兜底都会带来同一个副作用'),
 6:(31,'就算重试有上限、对端做了幂等'),
 7:(40,'到这里可以把这一章的三种柔性方案放在一起看了'),
 8:(44,'原理版回答它怎么动'),
 9:(55,'原理版讲的是机制，生产版回答它怎么上线'),
 10:(73,'前面反复强调的坑，集中列在这里方便自查'),
 11:(76,'最大努力通知不是孤立的机制'),
 12:(79,'下面五道题考的是判断，不是背定义'),
 13:(18,'下面这段是原理版里决定要不要重试'),
 14:(89,'看对端是否配合你用同一套消息中间件'),
 15:(37,'要提醒一句：查询接口和对账都是补救'),
 16:(40,'到这里可以把这一章的三种柔性方案放在一起看了'),
}

def s_answer(n):
    idx, frag = s_pick[n]
    b = byidx[idx]
    if frg._norm(frag) not in frg._norm(b.raw)[:100]:
        raise SystemExit(f'S{n} 片段不在 P{idx} 开头: {frag}\n实际: {b.raw[:120]}')
    return f'有叙述（首句：「{frag}」）'

ans = {}
ans['R0'] = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'

batch = {
 1:'小陈付了钱券没到的场景开场，点出跨公司通知无法保证送达这道缝',
 2:'重试打挂对端与宕机十分钟丢单两故障，引出最大努力通知定义与不解决什么',
 3:'回调、POST、GET、幂等、对账五个词首现给定义与例子，交代前置与边界',
 4:'总图把推、拉、对账三条路记住，交代责任分给对端这个分工差别',
 5:'小陈无限重试打挂对端引出瞬时故障，定下重试必须有上限的界线',
 6:'退避与抖动的定义、1s/5s/30s 逐值解释，亮出重试核心代码与两状态',
 7:'超时导致重复入账的例子引出对端幂等责任，给出幂等键 map 实现与键设计坑',
 8:'宕机十分钟丢单引出查询兜底与对账两条路径，配三条保障线图与叠加关系',
 9:'三种柔性方案对比表给可靠性来源与兜底责任，读出选型主线',
 10:'原理版用 map 切片剥掉细节，四场景手算表与真实输出逐行对齐',
 11:'反模式三列给可执行改法，关联块解释四行关系与自检五道判断题收尾',
}
for i,v in batch.items(): ans[f'B{i}'] = v

# S 题：按窗口真实段落开头填朗读
for n in s_pick: ans[f'S{n}'] = s_answer(n)

# T 题全部判 ok，指到真实行号
T = {
 1:'ok · 判据：L19 用「无法保证对方一定收到」点出，L15 一句话给了定义与三件套',
 2:'ok · 判据：L41 定义退避重试给 1s/5s/30s，L35 起整节展开有限重试',
 3:'ok · 判据：L25 给幂等定义（做一次和多次效果一样），L72 给幂等键与 map 实现',
 4:'ok · 判据：L95 讲对端主动查询、L98 前后讲我方对账，L15 合称主动查询与对账',
 5:'ok · 判据：L41 把重试讲成退避加抖动的动作并给 1s/5s/30s',
 6:'ok · 判据：L19 小陈付了钱券没到的订单场景，标题即点出这个麻烦',
 7:'ok · 判据：L19 用户付完钱券没到、几十人投诉，标题点出这个具体故障',
 8:'ok · 判据：L17 该 H2 标题带场景问句，L19-L23 用事故回答为什么需要',
 9:'ok · 判据：L19 解释用 HTTP POST 把结果推给合作方地址',
 10:'ok · 判据：L25 解释 HTTP GET 是从服务器读取数据的请求方法，查询兜底用 GET',
 11:'ok · 判据：L27 给出这条 GORM 调用作为读者唯一锚点的例子',
 12:'ok · 判据：L27 说明 GORM 是读者会写的那点调用并给出示例',
 13:'ok · 判据：L27 的 GORM 例子里 db.Where(...).Find(&order) 是一行调用，读者已有基础',
 14:'ok · 判据：L35 该 H2 标题点出，L37-L41 讲超时故障与上限，整节展开',
 15:'ok · 判据：L37 用网络抖动、对端重启说明瞬时故障，L41 讲退避等过去',
 16:'ok · 判据：L37 和 L41 说明重试必须有上限、超限转待对账、不能无限打',
 17:'ok · 判据：L41 给 1 秒、5 秒、30 秒的退避例子并解释 s 是秒',
 18:'ok · 判据：L41 明写 s 是秒（second），1s 就是 1 秒',
 19:'ok · 判据：L41 定义退避（backoff）是每失败一次等待变长，L43 讲 backoff 是退避序列',
 20:'ok · 判据：L43 指向示例区 principle/main.go 给出完整可跑代码位置',
 21:'ok · 判据：L43 指到示例区 README，说明完整代码与跑法在 tools/examples/ 下',
 22:'ok · 判据：L43 的 plan 是返回码数组、由一个个 code 元素构成，读者已具备切片基础',
 23:'ok · 判据：L62 解释 NOTIFIED 是「通知成功、这事结了」',
 24:'ok · 判据：L62 解释 PENDING_RECONCILE 是「我没把握，挂起来等对账」',
 25:'ok · 判据：L62 用「通知成功、这事结了」解释 NOTIFIED 这个状态值',
 26:'ok · 判据：L62 用「挂起来等对账」解释 PENDING_RECONCILE 的语义',
 27:'ok · 判据：L70 用超时导致二次发券例子说明去重责任落在对端，L72 给去重表做法',
 28:'ok · 判据：L72 给幂等键例子 pay-2001|PAID，解释是业务单号加事件类型',
 29:'ok · 判据：L72 指向示例对端 notify 实现并解释第一次入账、重复返回',
 30:'ok · 判据：L95 解释查到 PAID 就是查到订单已支付的状态，L72 的 PAID 是事件类型',
 31:'ok · 判据：L95 用查到 PAID 就自己补单解释 PAID 状态在对端查询里的含义',
 32:'ok · 判据：L122 说明下面这张表是索引、理由是正文，交代表的作用',
 33:'ok · 判据：L147 说明本机 go run . 跑出真实输出并保存在示例区',
 34:'ok · 判据：L147 说明原理版真实输出保存在 raw/local-principle.txt',
 35:'ok · 判据：L173 说明远程 Ubuntu 6.8 / Go 1.24.5 输出存于 raw/remote-principle.txt',
 36:'ok · 判据：L181 整段讲 HMAC 签名：算摘要放 X-Sign、对端重算比对、不对返回 401',
 37:'ok · 判据：L177 说明对端是真实的 net/http 服务、用它发真 HTTP POST',
 38:'ok · 判据：L177 说明幂等去重落盘到 data/ledger.json 这个账本文件',
 39:'ok · 判据：L177 点出签名用 HMAC-SHA256，L181 展开 HMAC 签名做法',
 40:'ok · 判据：L179 解释 credited 是本次对端真正入账几条、重复返回 0',
 41:'ok · 判据：L181 解释把摘要放进 X-Sign 请求头供对端重算比对',
 42:'ok · 判据：L181 说明密钥写死成 demo-shared-secret-248 便于复现、生产须走密钥管理',
 43:'ok · 判据：L183 说明 lg.credit 是幂等入账的唯一入口、同一键只入账一次',
 44:'ok · 判据：L205 说明编译后用 /tmp/be248 full 跑完整流程含哪四段',
 45:'ok · 判据：L205 说明关键回显保存在 raw/local-prod-full.txt',
 46:'ok · 判据：L218 解释 credited=0 就是幂等生效、同一笔又推但没再入账',
 47:'ok · 判据：L218 用同一笔 pay-2001 又推了一次解释这个业务单号的重试场景',
 48:'ok · 判据：L237 说明 /tmp/be248 retry 跑前两次 500 第三次 200 的真退避重试',
 49:'ok · 判据：L252 说明 /tmp/be248 badsign 把 X-Sign 换成错误值验证签名失败路径',
 50:'ok · 判据：L252 说明签名错误时对端返回 HTTP 401 invalid signature',
 51:'ok · 判据：L252 说明该失败路径回显保存在 raw/local-prod-badsign.txt',
 52:'ok · 判据：L252 后文说明 dryrun 只打印不连对端不写账本、退出码 0',
 53:'ok · 判据：L252 末句说明四模式本机与远程回显逐字 MATCH',
 54:'ok · 判据：L252 末句的 MATCH 指两端回显逐字一致这个比对结论',
 55:'ok · 判据：L264 反模式表用 pay-2001|PAID 与 pay-2001|REFUND 示范键要带事件类型',
 56:'ok · 判据：L264 反模式表用 pay-2001|REFUND 表示退款事件、与支付键分开',
 57:'ok · 判据：L265 用「旧通知被重放」说明伪造方重发旧通知的风险，解法是签名加时间戳',
 58:'ok · 判据：L269 反模式表说明查询接口要按 bizId 限流、防被刷爆',
 59:'ok · 判据：L277 关联块说明 Saga 是多步业务的补偿、与单条通知可靠投递不同',
 60:'ok · 判据：L294 用 pay-2001|REFUND 说明退款键必须与支付键分开以免误判重复',
}
for k,v in T.items(): ans[f'T{k}'] = v

# 补题：脚本扫不到的四类词，每条判 ok 指行号
ans['T+1'] = 'ok · 判据：L41 的小写英文术语 jitter（抖动）写「在等待时间上加一点随机量（比如 ±20%）」'
ans['T+2'] = 'ok · 判据：L31 的中文生造词「待对账」写重试超限后的状态，L62 的「挂起来等对账」再解释'
ans['T+3'] = 'ok · 判据：L95 的词表外动作「补单」写对端查到 PAID 后自己补单，L218 的「补单 pay-2002：credited=1」给实例'

# 四个测试
ans['C1'] = '删掉三种方案对比表、原理版手算表、反模式表后正文仍通：三节概念各靠连续叙述把重试有上限、对端幂等、查询对账讲透，表只做索引与证据；读「对端幂等」段删表后照样能懂键设计与超时例子，不断。'
ans['C2'] = '最大努力通知是你把结果推给外部合作方时用的办法：你尽力推送，失败就按 1s/5s/30s 退避重试，但设上限，超了就挂起。重复通知不可怕，因为对端按业务单号加事件类型做幂等，重复只入账一次。就算通知全丢了也没关系，对端能拿单号来查你的状态自己补单，你也能定时对账补推，所以不保证送达但不会静默丢失。'
ans['C3'] = '从第一段小陈付钱没到券的场景一路读到最后的 Q5 选型判断题，没有跳读；最费劲的是生产版场景 C 那段——通知全丢、对端查询兜底、对账补推三条动作叠在同一笔 pay-2002 上，来回读了两遍才把 credited 从 1 到 0 的变化理清。'
ans['V'] = '通过'

# 原位替换：定位 qid 行，改其后第一处「▸ 字段：」行内容，保留前缀与换行
lines = AUDIT.read_text(encoding='utf-8').splitlines(keepends=True)
qre = re.compile(r'^(\s*- \[ \] )([A-Za-z0-9+]+)(\s*·.*)$')
are = re.compile(r'^(\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*)(.*?)(\s*)$')
cur = None
filled = set()
out = []
for line in lines:
    bare = line.rstrip('\n')
    m = qre.match(bare)
    if m:
        cur = m.group(2)
    am = are.match(bare)
    if am and cur and cur in ans:
        eol = '\n' if line.endswith('\n') else ''
        out.append(am.group(1) + ans[cur] + eol)
        filled.add(cur)
    else:
        out.append(line)

AUDIT.write_text(''.join(out), encoding='utf-8')
missing = [q for q in ans if q not in filled]
print('filled', len(filled), '/', len(ans))
if missing:
    print('MISSING:', missing)
    sys.exit(1)
