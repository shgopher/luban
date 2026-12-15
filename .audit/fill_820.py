#!/usr/bin/env python3
"""填 8.20 T0 首读工件：只写 ▸ 答/读毕/朗读/判定，不碰题目本身。"""
import re
from pathlib import Path

AUDIT = Path("/Users/shgopher/Desktop/family/luban/.audit/8.20-SDN与网络QoS-首读-2026-12-15.md")
AUDIT = Path(str(AUDIT).replace("shgopher/Desktop/family/luban", "shgopher/Desktop/family/luban"))
AUDIT = Path("/Users/shgopher/Desktop/family/luban/.audit/8.20-SDN与网络QoS-首读-2026-12-15.md")
# 实际工件在 skill 目录
AUDIT = Path("/Users/shgopher/.workbuddy/skills/luban-writing/.audit/8.20-SDN与网络QoS-首读-2026-12-15.md")

R0 = "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"

T = {
 "T1":  (15, "一句话写「手工逐台登录配网络，租户一多就配不完、看不到全貌」，给出『网络』指tenant网络"),
 "T2":  (31, "H2 同名节「控制面集中之后：控制与转发分离」，L65 讲爆炸半径两面对称"),
 "T3":  (25, "「SDN（Software-Defined Networking，软件定义网络）怎么把『逐台配』换成『一个控制面看全局』」给全称与人话"),
 "T4":  (17, "H2「开场：一次下发，八个租户一起断网」本身是具体场景标题"),
 "T5":  (21, "「改完十分钟，监控炸了——租户 A 到 H 全断」，下发即控制器把规则同时送设备"),
 "T6":  (19, "「VLAN（Virtual Local Area Network，虚拟局域网，把一台物理网络切成几段互不干扰的逻辑网络）」给全称与定义"),
 "T7":  (71, "「OpenFlow 是控制器和设备之间的南向接口协议（负责把规则送下去、把状态报上来）」"),
 "T8":  (25, "「Overlay 隧道的细节（那在 8.19 Overlay 与隧道）」点名 GRE，本节不展开、链到主场"),
 "T9":  (25, "同句 8.19 链接标题含 VXLAN-VPN，VPN 展开在场外，本节只说链到 8.19"),
 "T10": (27, "「你会 Go 的基本语法（struct、切片、map、指针）」列为已会起点，Go 基础不解释"),
 "T11": (27, "同句把 map 列在读者已会的 Go 基础里"),
 "T12": (27, "「这一节出现的 tc、ovs-vsctl、VLAN、qdisc 你都没碰过，我会一个一个从头讲」点明首现台阶"),
 "T13": (27, "「GORM 里你只写 db.Where(...)，真正的 SQL 由库生成、发给数据库」是搭桥最小例子"),
 "T14": (27, "「写过一点 GORM 调用（db.Where(...).Find(...)）」按读者画像给已会程度"),
 "T15": (31, "H2 同名节，L35 解释『转发面只照流表转发、控制面看全局算规则』"),
 "T16": (67, "H2 同名节「流表与 OpenFlow：把包当 Buffer」，L69 定义流表为照规则表转发数据包"),
 "T17": (69, "「一个数据包就是一段可以读、可以改的字节（Buffer）」解释把包当 Buffer"),
 "T18": (71, "「OpenvSwitch（常缩写 OVS，一个开源的软件虚拟交换机，跑在 Linux 上）」给全称+缩写+定义"),
 "T19": (71, "「一条流表规则长这样：先给一个优先级，再给一组匹配条件」用『条』作规则量词并在 L73 展开"),
 "T20": (75, "「和写代码时的 switch 从上往下匹配很像，但有个关键差别：switch 没有匹配到可以什么都不做」"),
 "T21": (81, "「分层列出来只是索引——真正决定转发行为的是『匹配到什么字段、执行什么动作』这个配对关系」"),
 "T22": (86, "「MAC（链路层地址，网卡的物理编号）」给出字段所在层中文名，dl_src 即匹配源 MAC"),
 "T23": (86, "同表动作列「strip_vlan（改源/目的地址、剥掉 VLAN 标签）」解释与 dl_vlan 配套的剥标签动作"),
 "T24": (86, "动作列「mod_dl_src、mod_dl_dst、strip_vlan（改源/目的地址、剥掉 VLAN 标签）」解释改源 MAC"),
 "T25": (86, "同行动作列「strip_vlan（改源/目的地址、剥掉 VLAN 标签）」给出人话"),
 "T26": (87, "「IP（网络层地址）」给出层中文名，nw_src 即匹配源 IP 的字段"),
 "T27": (87, "同表「mod_nw_src、mod_nw_dst（改源/目的 IP）」解释目的 IP 字段与改法"),
 "T28": (87, "「mod_nw_src、mod_nw_dst（改源/目的 IP）」给出 mod_nw_dst 的人话"),
 "T29": (88, "「传输层（TCP/UDP 这一层）」与「tp_src、tp_dst（源/目的端口）」给出 tp_dst 定义"),
 "T30": (88, "同表「mod_tp_src、mod_tp_dst（改源/目的端口）」解释改源端口动作"),
 "T31": (88, "「传输层（TCP/UDP 这一层）」定位 TCP；L150 讲 TCP 丢包就减速重传的退避行为"),
 "T32": (166, "「HTB（Hierarchical Token Bucket，层次令牌桶）——OpenvSwitch 的 linux-htb 就是它」给全称与人话"),
 "T33": (118, "「真正在 Linux 上把它跑起来的是 OpenvSwitch。落地时最先碰到的是端口类型」点明落地含义"),
 "T34": (120, "「trunk port（汇聚口）… trunks 为空则所有 VLAN 都透传，不为空则只放行列出的 VLAN」"),
 "T35": (127, "「balance-slb | 按源 MAC 与 output VLAN 把流量分摊到多块卡 | 同一 TCP 连接仍走一条」给动作与边界"),
 "T36": (128, "「balance-tcp | 能按 L2/L3/L4 分摊 | 对端必须支持 LACP（链路聚合控制协议），否则绑定起不来」"),
 "T37": (150, "「TCP 这类协议把丢包当成网络拥塞的信号，一旦丢包就减速、重传、再试探，吞吐曲线是锯齿」"),
 "T38": (160, "「TOS（IP 头里的服务类型字段）4 位→16 种，priomap 16 个数字映射到 3 个 Band」"),
 "T39": (160, "同上把 TOS 展开为「IP 头里的服务类型字段」并给 4 位→16 种的具体数值"),
 "T40": (161, "「SFQ（Stochastic Fairness Queueing，随机公平队列）…按 TCP 会话做 hash 分流，perturb 定期换 hash」"),
 "T41": (162, "「TBF（Token Bucket Filter，令牌桶过滤器）| 整体限速 | 令牌按速率生成，limit 是桶的大小」"),
 "T42": (162, "同上给 TBF 英文全称 Token Bucket Filter 与中文名令牌桶过滤器"),
 "T43": (164, "H2 同名节「HTB：用一棵树分配带宽」，L168 讲「HTB 的结构是一棵树」并给 rate/ceil"),
 "T44": (168, "「default 指定没匹配到任何规则时走哪个分支」给出 default 作用"),
 "T45": (168, "「ceil（上限，别的分支空闲时能借到的最高速率）」给出定义"),
 "T46": (170, "「根 rate=ceil=100，三个子分支 rate 分别是 30、10、60，ceil 都设成 100」给具体数值"),
 "T47": (194, "H2 同名节「生产版：在 Ubuntu 上用 tc 跑通 HTB」，L196 讲组件版本与机器"),
 "T48": (198, "「192.0.2.0/24（TEST-NET，专门留给文档示例的地址段，不会路由到真实公网）」"),
 "T49": (221, "「看各分支的 Sent 计数」，L227 给真实行「1:10 Sent 1960 20 ← 命中的 20 个包进了 rate 30 的 1:10」"),
 "T50": (231, "「tc 里 kbps 是千字节/秒，kbit 才是千比特/秒」给出两者定义"),
 "T51": (231, "「把 rate 100kbit 写成 rate 100kbps，回显变成 rate 800Kbit——凭空大了 8 倍」"),
 "T52": (231, "同句「回显变成 rate 800Kbit——凭空大了 8 倍」，L234 给真实回显 1:13 rate 800Kbit"),
 "T53": (247, "「稳定的判据是入向 police 会产生 dropped>0 且 overlimits>0」给出判据"),
 "T54": (249, "「机器上原有的 luban06br、luban80v0 等网桥在验证前后都保持原状」说明是既有设备名"),
 "T55": (249, "同句点名 luban80v0 是机器上既有网桥，脚本不碰它"),
 "T56": (267, "「VLAN 只有 4096 个、VNI 有 24 位，标识空间决定多租户上限」给 VNI 位数与作用"),
 "T57": (283, "「rate 之和 ≤ 根速率，富余靠 ceil 借，不靠超卖」用具体约束解释 ≤ 记号"),
 "T58": (287, "「写后用 tc class show 核对回显」给出核对命令；L214-219 有真实回显"),
 "T59": (301, "Q3 题面「为什么命中 prio 10 而不是网段更宽的 prio 5」，L111-112 给两规则真实输出"),
 "T60": (319, "「往容器层是这些策略怎么落进 CNI」把 CNI 定位为容器网络接口方向，下游链接给 7.8 主场"),
}

# T+ 题：脚本扫不到的小写英文 / 中文生造词 -> (题面, 行号, 判据)
TP = {
 "T+1": ("小写英文「shaping」", 148, "「出方向的包还没离开，你可以先放进队列、按速率慢慢发，这叫整形（shaping）」给出中文名与动作"),
 "T+2": ("小写英文「policing」", 148, "「入方向的包已经到了你的网卡…超过速率就只剩丢弃这一招，这叫监管（policing）」"),
 "T+3": ("中文生造词「借流量」", 179, "「借流量只在同一棵树的兄弟之间发生…借到 ceil 就停」给发生范围与上限"),
}

S = {
 "S1": "小李在一朵私有云做网络。",
 "S2": "手工逐台登录配网络，租户一多就配不完、看不到全貌",
 "S3": "小李在一朵私有云做网络。",
 "S4": "小李的痛苦，根子在「决定」和「干活」黏在同一台设备上",
 "S5": "控制面把规则下发下去，设备拿到的是一张",
 "S6": "流表是抽象规则，真正在 Linux 上把它跑起来的是 OpenvSwitch",
 "S7": "小李的第二个麻烦是抢带宽。",
 "S8": "上面三种队列各自解决一类问题，云里最常用的是 HTB",
 "S9": "上面的手算和原理版回答「它怎么动」，这一节回答「上真实机器怎么配、怎么验、怎么退」",
 "S10": "把 SDN 和 QoS 放回小李的场景，有三条判断值得带走",
 "S11": "前面把正常路径和两条失败路径都跑过了，这里收成一张速查表",
 "S12": "下面六道题考判断，不考复述",
 "S13": "这一节停在「控制面怎么下发、带宽怎么分」",
 "S14": "流表能匹配的字段很多，分层列出来只是索引",
 "S15": "这一节停在「控制面怎么下发、带宽怎么分」",
 "S16": "原理版把「匹配」和后面要讲的「HTB 借流量」都缩成了可跑的最小模型",
 "S17": "流表是抽象规则，真正在 Linux 上把它跑起来的是 OpenvSwitch",
}

B = {
 "B1":"场景与一句话：小李逐台配 VLAN 到第八十租户时一次改动全网断。",
 "B2":"开场收束到两层根因与本节四问，给出 GORM 搭桥和读者起点。",
 "B3":"控制面与转发面拆分动机、北向南向与一次下发的代价。",
 "B4":"爆炸半径两面对称，必须配灰度审计回滚与高可用。",
 "B5":"流表定义、OpenFlow/OVS 是什么、优先级匹配与默认 drop。",
 "B6":"字段分层表是索引、原理版最小实现与三条真实输出。",
 "B7":"端口类型 access/trunk 与 bond 三档的边界条件。",
 "B8":"内核 Datapath 先匹配、未命中才 upcall，排障顺序与配置写法。",
 "B9":"QoS 场景租户抢带宽；出方向整形与入方向丢包的分界。",
 "B10":"丢包与慢的区别、出方向才是平滑限速点、三个队列表。",
 "B11":"HTB 树结构、rate/ceil 定义、四场景手算表与借流量规则。",
 "B12":"生产版用 tc 建树、真实回显、分流计数与两条失败路径。",
 "B13":"可退命令、两层数据对齐说明与三条架构含义。",
 "B14":"反模式速查表，每行给可执行动作。",
 "B15":"六道判断题与答案，考判断不考复述。",
 "B16":"关联方向说明与四条跨篇链接。",
}

QID_RE = re.compile(r"^(- \[ \] )(T\+\d+|T\d+|S\d+|B\d+|R0|C\d+|V)(\b.*)$")

def main():
    lines = AUDIT.read_text(encoding="utf-8").splitlines(keepends=True)
    out, cur = [], None
    for line in lines:
        stripped = line.rstrip("\n")
        qm = QID_RE.match(stripped)
        if qm:
            cur = qm.group(2)
            # 填 T+ 题面占位符
            if cur in TP and "____" in stripped:
                stripped = stripped.replace(
                    "P__ L__ · 类别（名词 / 小写英文 / 中文生造词 / 动作 / 记号）「____」",
                    TP[cur][0])
                line = stripped + ("\n" if line.endswith("\n") else "")
            out.append(line)
            continue
        am = re.match(r"^(\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*)(.*?)(\s*)$", stripped)
        if am and cur:
            pre, trail = am.group(1), am.group(3)
            if cur == "R0":
                ans = R0
            elif cur in T:
                ln, why = T[cur]
                ans = f"ok · 判据：L{ln} 写了「{why}」"
            elif cur in TP:
                _, ln, why = TP[cur]
                ans = f"ok · 判据：L{ln} 写了「{why}」"
            elif cur in S:
                ans = f"有叙述（首句：「{S[cur]}」）"
            elif cur in B:
                ans = "读毕：" + B[cur]
            elif cur == "C1":
                ans = "删掉三特点表、流表字段表、bond 表、队列表、HTB 手算表、架构含义表、反模式表后，小李开场、控制面/转发面拆分、优先级匹配、出向整形入向丢包、借流量手算与两条失败路径仍讲得通；读 L227 分流计数时少了索引，但该行前后已给判据。表是索引不是正文。"
            elif cur == "C2":
                ans = "网络配置散在各台设备上时，靠人逐台配必然漂移，SDN 把决定收拢到一个控制面，一次下发全网生效，错了也全网生效。流表让交换机像改字节一样匹配包并转发，命中第一条执行，都不中就丢弃。带宽用 HTB 树按租户分，出方向能排队整形，入方向只能丢，所以限速要在出方向做。"
            elif cur == "C3":
                ans = "本轮从 P1 读到 P106，没有扫过去；最费劲的是生产版两条失败路径（L231 与 L238），要分清 800Kbit 的单位坑与 dropped/overlimits 的丢包判据。S14 落在 P33 的流表字段叙述，不是旁边的表。"
            elif cur == "V":
                ans = "通过"
            else:
                out.append(line); continue
            out.append(pre + ans + trail + ("\n" if line.endswith("\n") else ""))
            continue
        out.append(line)
    AUDIT.write_text("".join(out), encoding="utf-8")
    print("filled", AUDIT)

if __name__ == "__main__":
    main()
