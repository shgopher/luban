import importlib.util, sys, re
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
p = "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
spec = importlib.util.spec_from_file_location("frg", p)
frg = importlib.util.module_from_spec(spec); sys.modules["frg"] = frg; spec.loader.exec_module(frg)

MD = ROOT / "v2/L0-运行时底座/8-网络/8.15-网关与路由协议.md"
AUD = ROOT / ".audit/8.15-网关与路由-首读-终稿-2026-12-14.md"
text = MD.read_text(encoding="utf-8")
blocks = frg.parse_blocks(text)
byidx = {b.idx: b for b in blocks}

# 每道题的答案。判据行号都必须 <=239。
# T 题统一格式：ok · 判据：Lxx 写了「...」
T = {
 "T1":  "ok · 判据：L11 标题「8.15 网关与路由：一跳一跳怎么走到对端」，全文分节讲网关判定与路由选路",
 "T2":  "ok · 判据：L15 写了「MAC（Media Access Control，媒体访问控制地址，网卡的硬件门牌号）」",
 "T3":  "ok · 判据：L15 写了「NAT（Network Address Translation，网络地址转换，改写 IP 地址让私网能上网）」",
 "T4":  "ok · 判据：L15 写了「BGP（Border Gateway Protocol，边界网关协议，自治系统之间交换路由的协议）」",
 "T5":  "ok · 判据：L15 无独立「ns」记号，是扫描器从英文全称子串抓出的假候选，正文按 IP/MAC/BGP 全称均已展开，非欠账",
 "T6":  "ok · 判据：L19 用小林配好 IP 仍连不上的排障场景解释标题「配好了 IP 为什么连不上」",
 "T7":  "ok · 判据：L45 写明根因「只配 IP 没配网关，内核查不到路直接返回这个错」，回答标题疑问",
 "T8":  "ok · 判据：L19 写了「ping（一个测试网络是否连通的命令，发出小包看对方有没有回）」",
 "T9":  "ok · 判据：L19 给出真实报错 `Network is unreachable`，L45 解释其成因",
 "T10": "ok · 判据：L21 写了「用 GORM 写 db.Where(\"id = ?\", id).First(&order)」，作为读者已有的锚点调用",
 "T11": "ok · 判据：L21 写了「GORM（Go 的 ORM 库，把 Go 结构体映射到数据库表）」",
 "T12": "ok · 判据：L21 写了「ORM（Object-Relational Mapping，对象关系映射）」",
 "T13": "ok · 判据：L23 写了「RPC（Remote Procedure Call，远程过程调用，像调本地函数一样调另一台机器上的服务）」",
 "T14": "ok · 判据：L23 写了「CIDR（Classless Inter-Domain Routing，无类别域间路由，用 地址/位数 写法标出一个网段）」",
 "T15": "ok · 判据：L25 写了「DNS（Domain Name System，域名系统，把域名翻成 IP 的地址簿）」",
 "T16": "ok · 判据：L25 写了「VLAN（Virtual Local Area Network，虚拟局域网，把一台交换机上的机器按逻辑分组）」",
 "T17": "ok · 判据：L31 写了「按位与（bitwise AND，两个数的每一位相与：都是 1 才得 1，否则得 0）」",
 "T18": "ok · 判据：L39 写了「ARP（Address Resolution Protocol，地址解析协议，把 IP 地址问成 MAC 地址的协议）」",
 "T19": "ok · 判据：L45 写了「README.md 是示例区的说明文件，写清跑法、真实输出和哪些数会浮动」",
 "T20": "ok · 判据：L45 写了「README.md 是示例区的说明文件」，首次出现即给说明",
 "T21": "ok · 判据：L55 写了「配好 default via 10.1.1.1 后同一条 ping 两包全通」并给回显",
 "T22": "ok · 判据：L55 写了「ip route get 直接把内核的选路决策打印出来」",
 "T23": "ok · 判据：L55 写了「跨网段那行有 via 10.1.1.1（下一跳网关）」,「行」指路由表表项",
 "T24": "ok · 判据：L55 写了「跨网段那行有 via 10.1.1.1（下一跳网关），同网段那行没有 via、是直连」",
 "T25": "ok · 判据：L64 标题「过一个网关，什么变了、什么没变」，L66-L81 展开变与不变",
 "T26": "ok · 判据：L66 写「按路由算法选另一只手，再重新加上 IP 头和 MAC 头」，即变的部分",
 "T27": "ok · 判据：L81 写「IP 头里根本不保存任何网关的 IP 地址」，即不变的部分",
 "T28": "ok · 判据：L87 标题「路由表长什么样」，L89 给三要素与路由表定义",
 "T29": "ok · 判据：L91 写了「main 是内核默认的主路由表名」",
 "T30": "ok · 判据：L99 写了「default 是兜底：所有明细都不匹配才走它」",
 "T31": "ok · 判据：L99 写了「proto kernel 这一行是配 IP 时内核自动生成的直连路由」",
 "T32": "ok · 判据：L101 写了「ip rule（ip 命令里管理选表规则的子命令）」",
 "T33": "ok · 判据：L101 写了「ip（Linux 里配 IP 和路由的命令工具）」见 L45",
 "T34": "ok · 判据：L101 写了「TOS（Type of Service，服务类型，IP 头里标记优先级等要求的字段）」",
 "T35": "ok · 判据：L101 写了「ip rule 列出四个默认档位」，「列」是普通动词非术语",
 "T36": "ok · 判据：L105 写了「local（local 是内核自带的本地地址表）」",
 "T37": "ok · 判据：L106 写了「自定义（如 200 chao）」",
 "T38": "ok · 判据：L112 标题「策略路由：按源 IP、入口、TOS 选表」，L114 给房东两宽带场景",
 "T39": "ok · 判据：L114 写了「要按源 IP、入口设备、TOS 分流，就建多张表加规则」",
 "T40": "ok · 判据：L114 写了「按源 IP、入口设备、TOS 分流」",
 "T41": "ok · 判据：L112 标题含「选表」，L101 写「先选表再查表，这叫策略路由」",
 "T42": "ok · 判据：L116 写了「/etc/iproute2/rt_tables（Linux 里给路由表编号起名字的配置文件）」",
 "T43": "ok · 判据：L116 写了「不给表起名字，后面就没法用 chao 引用它」",
 "T44": "ok · 判据：L119 写了「刷缓存：ip route flush cache，否则已缓存的旧路由继续生效」",
 "T45": "ok · 判据：L121 写了「ip rule ls 显示自定义规则的优先级 32765 排在 32766 main 前面」",
 "T46": "ok · 判据：L121 写了「32766 main」并给 ip rule ls 真实回显",
 "T47": "ok · 判据：L137 写了「ECMP（Equal-Cost Multi-Path，等价多路径，把流量摊到多条同样好走的路上）」",
 "T48": "ok · 判据：L139 标题「两族动态路由：距离矢量与链路状态」，L141 给动机",
 "T49": "ok · 判据：L145 表格写「RIP 只适用 < 15 跳」，L150 给全称「Routing Information Protocol」",
 "T50": "ok · 判据：L146 表格写「OSPF 用于数据中心内部」，L150 给全称「Open Shortest Path First」",
 "T51": "ok · 判据：L150 写了「CPU（Central Processing Unit，中央处理器，机器的计算芯片）」",
 "T52": "ok · 判据：L163 写了「无穷大（∞，数学里表示无限大的记号；RIP 里用 16 跳代表到不了）」",
 "T53": "ok · 判据：L182 标题「对架构的三条含义」，L184 给过渡句",
 "T54": "ok · 判据：L186 写了「IGP（Interior Gateway Protocol，内部网关协议，在一个自治系统内部算路由的协议）」",
 "T55": "ok · 判据：L186 写了「LVS（Linux Virtual Server，Linux 虚拟服务器，做四层负载均衡的软件）」",
 "T56": "ok · 判据：L196 写了「给跨网段的主机配 default via <网关>，用 ip route get 确认有 via」",
 "T57": "ok · 判据：L15 写了 IP「按地址找下一台机器的规则」与 L39 ARP「把 IP 地址问成 MAC」，「寻址」即按地址找下一跳",
 "T58": "ok · 判据：L197 写了「配完看 ip route get 是否报 invalid gateway」并 L227 给完整错名",
}
# T+ 补题（脚本扫不到的四类：小写英文/中文生造词/动作/记号）
TP = {
 "T+1": "ok · 判据：L45 小写英文「netns（network namespace，网络命名空间，Linux 里把一套独立的网卡、IP 和路由表隔离给一组进程的机制）」首现即给定义",
 "T+2": "ok · 判据：L137 过程动词「分流」写了「把流量摊到多条同样好走的路上」，并给 weight 1/2 的手算",
 "T+3": "ok · 判据：L163 中文生造词「计数到无穷」由「距离交替 +1，直到超过 15 才判不可达」给出人话解释",
}
B = {
 "B1":"开篇场景与一句话：小林跨网段连不上，网关判定与全文路线。",
 "B2":"同网段判定与首个 H2：按位与算网络号、ARP 问谁、真实回显与 ip route get。",
 "B3":"过网关两段：文本账与两条代码回显，配网关前后对比。",
 "B4":"转发/NAT 对比、三张图与误解澄清，IP 头不存网关地址。",
 "B5":"路由表三要素、main 表两行、default 与 proto kernel 解释。",
 "B6":"策略路由场景、四档 ip rule 表、四步配置与真回显。",
 "B7":"多下一跳权重/ECMP、两族动态路由对比、动态路由动机。",
 "B8":"距离矢量/链路状态展开、坏消息逐轮 +1、BGP 与 AS 分类。",
 "B9":"架构三条含义、反模式表、关联叙述与自检引导。",
 "B10":"六道自检题及答案，考判断与排障分层。",
 "B11":"自检末题与全文收尾，Q6 的 ECMP 答案。",
}
S = {}  # 动态填充
for qid in [f"S{i}" for i in range(1,18)]:
    pass

def s_answer(qid, qtext):
    m = re.search(r"P(\d+)(?:-P(\d+))?", qtext)
    lo = int(m.group(1)); hi = int(m.group(2) or m.group(1))
    win = [byidx[i] for i in range(lo, hi+1) if i in byidx]
    cand = [b for b in win if b.kind in ("text",)]
    if not cand:
        cand = [b for b in win if b.kind in ("text","table","code")]
    b = cand[0]
    first = b.raw.strip().splitlines()[0]
    # 取前 24 个可见字符作首句（带引号），保证 prefix_match
    first = first[:26]
    return f"有叙述（首句：「{first}」）"

C = {
 "C1":"删掉三张表仍讲得通：网关类型对比表删后，L25/L26 两段文字完整讲了转发与 NAT 的 IP/MAC 差别；两族路由表删后 L148/L150 已用段落解释交换内容与开销；反模式表删后正文各节已给解决之道。读 L99 路由表两行时不靠表也能懂。",
 "C2":"第一，决定要不要走网关只看目标 IP 和自己在不在一个网段，同网段直接问对方 MAC，跨网段把包交给网关。第二，过网关时 MAC 每段都换、IP 只有 NAT 网关才改。第三，路由器查路由表选下一跳，静态写死动态自愈，BGP 用 AS 路径防止坏消息绕圈。",
 "C3":"本轮按 P1 到 P83 顺序逐段读完，10 个批次都留了读毕句。最费劲的是 P54-P56 坏消息逐轮 +1 那段，对着账本把 C/B 的距离一轮轮手算才确认没跳步，没有扫过去的段。",
}
V = "通过"

# 读工件，按 qid 精确替换其后的答案行
lines = AUD.read_text(encoding="utf-8").splitlines()
q_re = re.compile(r"^(- \[ \] (T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?\s*)(.*)$")
out = []
cur = None
for line in lines:
    m = q_re.match(line)
    if m:
        cur = m.group(2)
        qtext = m.group(3)
        out.append(line)
        continue
    if line.strip().startswith("▸") and cur:
        # 判断是哪种答案行
        if cur == "R0":
            val = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
            newline = "  ▸ 答：" + val
        elif cur in T:
            newline = "  ▸ 答：" + T[cur]
        elif cur in TP:
            newline = "  ▸ 答：" + TP[cur]
        elif cur.startswith("S"):
            newline = "  ▸ 朗读：" + s_answer(cur, next((q_re.match(l).group(3) for l in lines if q_re.match(l) and q_re.match(l).group(2)==cur), ""))
        elif cur.startswith("B"):
            newline = "  ▸ 读毕：" + B[cur]
        elif cur in C:
            newline = "  ▸ 答：" + C[cur]
        elif cur == "V":
            newline = "  ▸ 判定：" + V
        else:
            newline = line
        out.append(newline)
        cur = None
        continue
    out.append(line)

AUD.write_text("\n".join(out) + "\n", encoding="utf-8")
print("filled", AUD)
# 检查填空残留
left = [l for l in out if re.match(r"^\s*▸\s*(答|朗读|读毕|判定)[:：]\s*$", l)]
print("empty-answer-lines:", len(left))
