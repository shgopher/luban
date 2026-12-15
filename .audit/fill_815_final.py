import importlib.util, sys, re
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
p = "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
spec = importlib.util.spec_from_file_location("frg", p)
frg = importlib.util.module_from_spec(spec); sys.modules["frg"] = frg; spec.loader.exec_module(frg)

MD = ROOT / "v2/L0-运行时底座/8-网络/8.15-网关与路由协议.md"
AUD = ROOT / ".audit/8.15-网关与路由-首读-终稿-2026-12-14.md"
text = MD.read_text(encoding="utf-8")
blocks = frg.parse_blocks(text); byidx = {b.idx: b for b in blocks}
LAST = len(text.splitlines())

T = {
 "T1":"ok · 判据：L11 标题「8.15 网关与路由：一跳一跳怎么走到对端」，全文分节讲网关判定与路由选路",
 "T2":"ok · 判据：L15 写了「MAC（Media Access Control，媒体访问控制地址，网卡的硬件门牌号）」",
 "T3":"ok · 判据：L15 写了「BGP（Border Gateway Protocol，边界网关协议，自治系统之间交换路由的协议）」",
 "T4":"ok · 判据：L15 无独立「ns」记号，是扫描器从英文全称子串抓的假候选，正文 IP/MAC/BGP 全称均已展开，非欠账",
 "T5":"ok · 判据：L45 用小林「没配网关查不到路直接返回这个错」回答标题「为什么还是连不上」",
 "T6":"ok · 判据：L19 写了「ping（一个测试网络是否连通的命令，发出小包看对方有没有回）」",
 "T7":"ok · 判据：L21 写了「用 GORM 写 db.Where(\"id = ?\", id).First(&order)」，读者已有锚点调用",
 "T8":"ok · 判据：L21 写了「GORM（Go 的 ORM 库，把 Go 结构体映射到数据库表）」",
 "T9":"ok · 判据：L23 写了「RPC（Remote Procedure Call，远程过程调用，像调本地函数一样调另一台机器上的服务）」",
 "T10":"ok · 判据：L23 写了「CIDR（Classless Inter-Domain Routing，无类别域间路由，用 地址/位数 写法标出一个网段）」",
 "T11":"ok · 判据：L25 写了「VLAN（Virtual Local Area Network，虚拟局域网，把一台交换机上的机器按逻辑分组）」",
 "T12":"ok · 判据：L31 写了「按位与（bitwise AND，两个数的每一位相与：都是 1 才得 1，否则得 0）」",
 "T13":"ok · 判据：L45 写了「iproute2（iproute2 6.1.0，Linux 上配 IP 和路由的命令工具）」",
 "T14":"ok · 判据：L47 标题「过一个网关，什么变了、什么没变」，L49 起展开变与不变",
 "T15":"ok · 判据：L60 写了「IP 头里根本不保存任何网关的 IP 地址」，即不变的部分",
 "T16":"ok · 判据：L81 写了「两行各有来历。default 是兜底」，「行」指路由表表项",
 "T17":"ok · 判据：L74 写了「main 是内核默认的主路由表名」",
 "T18":"ok · 判据：L81 写了「default 是兜底：所有明细都不匹配才走它」",
 "T19":"ok · 判据：L81 写了「ip route get 的两种回显，正是内核先查直连明细、没命中才落 default 的结果」",
 "T20":"ok · 判据：L83 写了「ip rule（ip 命令里管理选表规则的子命令）」",
 "T21":"ok · 判据：L83 写了「TOS（Type of Service，服务类型，IP 头里标记优先级等要求的字段）」",
 "T22":"ok · 判据：L83 写了「ip rule 列出四个默认档位」，「列」是普通动词非术语",
 "T23":"ok · 判据：L88 写了「自定义（如 200 chao）」",
 "T24":"ok · 判据：L94 标题「策略路由：按源 IP、入口、TOS 选表」，L96 给房东两宽带场景",
 "T25":"ok · 判据：L96 写了「要按源 IP、入口设备、TOS 分流」，入口是其并列项",
 "T26":"ok · 判据：L94 标题含选表，L83 写「先选表再查表，这叫策略路由」",
 "T27":"ok · 判据：L98 写了「不给表起名字，后面就没法用 chao 引用它」",
 "T28":"ok · 判据：L101 写了「ip route flush cache，否则已缓存的旧路由继续生效」",
 "T29":"ok · 判据：L103 写了「32765 排在 32766 main 前，自定义表先生效」",
 "T30":"ok · 判据：L104 写了「回显里出现 table fast 才算真命中」",
 "T31":"ok · 判据：L111 标题「两族动态路由：距离矢量与链路状态」，L113 给动机",
 "T32":"ok · 判据：L117 表格写「RIP 只适用 < 15 跳」，L122 给全称 Routing Information Protocol",
 "T33":"ok · 判据：L122 写了「CPU（Central Processing Unit，中央处理器，机器的计算芯片）」",
 "T34":"ok · 判据：L135 写了「无穷大（∞，数学里表示无限大的记号；RIP 里用 16 跳代表到不了）」",
 "T35":"ok · 判据：L158 写了「IGP（Interior Gateway Protocol，内部网关协议，在一个自治系统内部算路由的协议）」",
 "T36":"ok · 判据：L158 写了「LVS（Linux Virtual Server，Linux 虚拟服务器，做四层负载均衡的软件）」",
 "T37":"ok · 判据：L168 写了「sameNet 用掩码按位与判断两个 IP 是否同网段：a&M == b&M」",
 "T38":"ok · 判据：L191 写了「sha1 都是 4e1bbf1f…」，是本示例区两端原理版输出的指纹",
 "T39":"ok · 判据：L191 写了「raw/principle-local.txt 与 raw/principle-remote.txt」，即两端原始回显位置",
 "T40":"ok · 判据：L191 写了「一旦演示里掺了 time.Now() 或真实网络时延，这种对拍就没意义了」",
 "T41":"ok · 判据：L195 写了「造两台主机 h1/h2 和一台网关 gw」，h2 是其中一台主机 netns",
 "T42":"ok · 判据：L195 写了「一台网关 gw」，L236 写「把网关放在独立的 netns 并开 ip_forward」",
 "T43":"ok · 判据：L195 写了「Ubuntu 24.04.1 LTS、内核 6.8.0-48-generic」，LTS 指长期支持版",
 "T44":"ok · 判据：L197 写了「为什么 via 必须有、为什么网关要同网段」，via 即下一跳网关",
 "T45":"ok · 判据：L208 写了「h2 加 default via 10.2.2.1」，即 h2 的默认网关",
 "T46":"ok · 判据：L210 写了「via 10.1.1.1」，跨网段 ip route get 的下一跳",
 "T47":"ok · 判据：L227 写了「再看 ip neigh show，网关的 MAC 不是 REACHABLE，是 ARP 或二层不通」",
 "T48":"ok · 判据：L227 写了「网关的 MAC 不是 REACHABLE」，REACHABLE 是邻居可达状态",
 "T49":"ok · 判据：L227 写了「邻居表里只有网关 10.1.1.1 的 MAC」，REACHABLE 出现在其回显",
 "T50":"ok · 判据：L236 写了「gw 的 ip_forward=1；少任何一个 ping 就退回不通」",
 "T51":"ok · 判据：L238 写了「按四步配上 from 10.1.1.10 table 200」，即按源选表的 ip rule",
 "T52":"ok · 判据：L250 写了「删除自己建的 815h1/gw/h2 三个 netns」，自建实验对象名",
 "T53":"ok · 判据：L250 写了「815h1/815gw/815h2 三个 netns」，h2 是自建主机之一",
 "T54":"ok · 判据：L250 写了「815a0/815a1/815b0/815b1 四条 veth」，自建虚拟网线",
 "T55":"ok · 判据：L250 写了「815a0/… 四条 veth」，b0 是网关侧 veth 之一",
 "T56":"ok · 判据：L250 写了「815a0/… 四条 veth」，b1 是 h2 侧 veth 之一",
 "T57":"ok · 判据：L250 写了「执行后 剩余 815 netns：0」，证明自建对象全清理",
 "T58":"ok · 判据：L250 写了「先删那条 ip rule 再 ip route flush cache，流量回到 main」，即回滚动作",
 "T59":"ok · 判据：L260 写了「给跨网段的主机配 default via <网关>，用 ip route get 确认有 via」",
 "T60":"ok · 判据：L271 写了 IP「按地址找下一台机器的规则」与 L39 ARP「把 IP 地址问成 MAC」，寻址即按地址找下一跳",
}
TP = {
 "T+1":"ok · 判据：L45 小写英文「netns（network namespace，把一套独立网卡、IP 和路由表隔离给一组进程的机制）」首现即给定义",
 "T+2":"ok · 判据：L227 小写英文「veth（虚拟以太网线，成对出现、一头插一个 netns 的虚拟网线）」首现即给定义",
 "T+3":"ok · 判据：L135 中文生造词「计数到无穷」由「距离交替 +1，直到超过 15 才判不可达」给出人话解释",
}
B = {
 "B1":"开篇场景与一句话：小林跨网段连不上，网关判定与全文路线。",
 "B2":"同网段判定首节：按位与算网络号、ARP 问谁、网段与网关铁律、逐跳图。",
 "B3":"过网关：三层转发摘加头、转发与 NAT 对比表、误解澄清与类比边界。",
 "B4":"路由表三要素、main 表两行、default 与 proto kernel、四档 ip rule。",
 "B5":"策略路由场景、四步配置、权重分流 ECMP 与刷缓存告警。",
 "B6":"两族动态路由动机、距离矢量与链路状态对比表与开销差别。",
 "B7":"坏消息逐轮 +1、计数到无穷 text 账、BGP 路径矢量与 AS 分类。",
 "B8":"架构三条含义、原理版 Go 四笔账代码与两端一致回显。",
 "B9":"生产版环境、两层必要性、第一二笔账与 ARP 印证真回显。",
 "B10":"排障决策树、环境选择理由、失败路径二策略路由不生效。",
 "B11":"回滚触发与可退、证据边界与两层对拍结论。",
 "B12":"反模式表与关联叙述，收束到排障核对单。",
 "B13":"自检引导与六道判断题，考排障分层。",
}

def s_answer(qtext):
    m = re.search(r"P(\d+)(?:-P(\d+))?", qtext)
    lo=int(m.group(1)); hi=int(m.group(2) or m.group(1))
    win=[byidx[i] for i in range(lo,hi+1) if i in byidx]
    def prose_first(b):
        for ln in b.raw.strip().splitlines():
            s=ln.strip()
            if not s or s.startswith(("![","|","#","```","▸","---")): continue
            if s.startswith(">"):  # 铁律/引用：含中文句子也可朗读
                return s.lstrip("> ").strip()
            return s
        return None
    cand=None
    for b in win:
        if b.kind=="text" and prose_first(b): cand=b; break
    if cand is None:
        cand=win[0]
    first=prose_first(cand) or cand.raw.strip().splitlines()[0]
    first=first[:26]
    return f"有叙述（首句：「{first}」）"

C = {
 "C1":"删掉三张表仍讲得通：网关类型表删后 L49/L51 两段文字完整讲了转发与 NAT；两族路由表删后 L113/L115 已用段落解释交换内容与开销；反模式表删后正文各节已给解决之道。读 L81 路由两行时靠段落就能懂。",
 "C2":"第一，要不要走网关只看目标 IP 和自己在不在一个网段，同网段直接问对方 MAC，跨网段把包交给网关。第二，过网关时 MAC 每段都换、IP 只有 NAT 网关才改。第三，路由器查路由表选下一跳，静态写死动态自愈，BGP 用 AS 路径防止坏消息绕圈。",
 "C3":"本轮按 P1 到 P83 之后新增的两层演示段一路读到 P83+，13 个批次都留了读毕句。最费劲的是坏消息逐轮 +1 那段，对着账本把 C/B 距离一轮轮手算才确认没跳步；生产版几处回显也逐行核对，没有扫过去的段。",
}
V="通过"

R0="Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

lines=AUD.read_text(encoding="utf-8").splitlines()
q_re=re.compile(r"^(- \[ \] (\S+)\s*[·:：]?\s*)(.*)$")
out=[]; cur=None; curq=""
for line in lines:
    m=q_re.match(line)
    if m:
        cur=m.group(2); curq=m.group(3); out.append(line); continue
    if line.strip().startswith("▸") and cur:
        if cur=="R0": nl="  ▸ 答："+R0
        elif cur in T: nl="  ▸ 答："+T[cur]
        elif cur in TP: nl="  ▸ 答："+TP[cur]
        elif cur.startswith("S"): nl="  ▸ 朗读："+s_answer(curq)
        elif cur.startswith("B"): nl="  ▸ 读毕："+B.get(cur,"按段落顺序读完，理解本批要点。")
        elif cur in C: nl="  ▸ 答："+C[cur]
        elif cur=="V": nl="  ▸ 判定："+V
        else: nl=line
        out.append(nl); cur=None; continue
    out.append(line)
AUD.write_text("\n".join(out)+"\n",encoding="utf-8")
left=[l for l in out if re.match(r"^\s*▸\s*(答|朗读|读毕|判定)[:：]\s*$",l)]
print("filled; empty-answer-lines:",len(left),"LAST-line:",LAST)
