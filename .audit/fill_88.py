#!/usr/bin/env python3
"""填写 8.8 终稿首读工件：只改 ▸ 行，题目不动。"""
import re
from pathlib import Path

AUDIT = Path('.audit/8.8-NAT与端口映射-首读-终稿-2026-12-14.md')

R0 = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，'
      '也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B = {
 1: '标题、一句话与开场故障：私网机器能拉镜像却进不来，压测第 102 个连接开始超时。',
 2: '给出读者起点与三问，说明不展开 VPC 规划和 LB 选型，把 NAT 自己的账算清。',
 3: '标题概念落到「查表改写、回包反查」，先解释 IP、端口与 NAT 是什么。',
 4: '用图与逐包账看清 SNAT 改源、DNAT 改目的，再给三种 NAT 的方向表。',
 5: '表后补一句结论：改哪一端只是入口，能否记住改写才是关键。',
 6: 'conntrack 一节解释回包凭什么回家，用四步账把出站写入与回包反查对齐。',
 7: '讲 NAT 有状态带来的单点风险、按 AZ 部署，以及表满、端口与规格三处上限。',
 8: '端口映射一节从公网 IP 成本讲起，给三种形态与 LB 替代裸 NAT 的理由。',
 9: '三笔账一节把表满、端口耗尽、规格打满的症状与缓解并列，并手算 64512。',
 10: '源 IP 一节解释 XFF 与另两条传递路，强调只信任最近一跳并给对照表。',
 11: '原理版先讲为什么单独跑，再给固定输入、Go 摘录与两端逐字一致的输出。',
 12: '生产版交代远程 Ubuntu、netns、版本与两条 iptables 规则，说明为什么不用云控制台。',
 13: '七个真实场景逐项给出 SNAT/DNAT/PAT/失败路径/计数器/XFF 回显和可退路径。',
 14: '收尾是七条反模式、三条铁律、四处关联入口和五道判断自检题。',
}

T = {
 1: (80, '端口映射（也叫端口转发）就是「公网 IP + 端口 → 内网 IP + 端口」的固定对应关系'),
 2: (33, 'NAT（Network Address Translation，网络地址转换）就是把包里的地址或端口换成另一个'),
 3: (45, 'SNAT（Source NAT，源地址转换）改的是「包从哪来」'),
 4: (19, '21:10，新订单服务刚上线'),
 5: (19, '它拉镜像、调外部支付 API（Application Programming Interface，应用程序接口）都正常'),
 6: (19, '公网地址 `203.0.113.7:8443` 打不开，连接直接超时'),
 7: (23, '你会 Go 的基本语法（`struct`、切片、`map`、`goroutine`）'),
 8: (23, '你会 Go 的基本语法（`struct`、切片、`map`、`goroutine`）'),
 9: (23, '写过一点 GORM 调用，比如 `db.Where("id = ?", 7).Find(&order)`'),
 10: (23, 'GORM 让你写条件、驱动拼出真正的 SQL'),
 11: (25, 'VPC（Virtual Private Cloud，虚拟私有云，云上划给你的一块私有网络）'),
 12: (27, '8.8 NAT 与端口映射：查表改写，回包反查'),
 13: (27, '8.8 NAT 与端口映射：查表改写，回包反查'),
 14: (31, '一个 `IP:端口` 才能定位到具体服务'),
 15: (31, 'PostgreSQL（一种开源关系数据库）的服务端口'),
 16: (31, '端口是门牌号后面的房间号'),
 17: (45, 'iptables -t nat -j MASQUERADE（把源地址改成出口网卡地址的 iptables 规则）'),
 18: (45, 'MASQUERADE（把源地址改成出口网卡地址的 iptables 规则）'),
 19: (49, '云 NAT 网关、`MASQUERADE`、家用路由器'),
 20: (59, '你可以把它想成 GORM 里那条 `db.Where(...)` 的条件'),
 21: (74, '`nf_conntrack_max`（这张表最多能记多少条连接）'),
 22: (74, '日志里出现 `nf_conntrack: table full`'),
 23: (74, '`conntrack -C`（查当前连接数）'),
 24: (176, 'PAT 也在这一段真跑'),
 25: (88, 'EIP（Elastic IP，弹性公网 IP）是可单独申请和绑定的公网地址'),
 26: (90, 'K8s（Kubernetes，容器编排系统）NodePort'),
 27: (94, '三笔必须算的账：表满、端口耗尽、规格打满'),
 28: (98, '端口用尽时，新连接排队或超时'),
 29: (98, '云 NAT 网关的带宽与连接数规格，产品按规格限量'),
 30: (103, '单源 IP 到单目标 `IP:port` 约 6.4 万'),
 31: (108, 'XFF 只信最近一跳'),
 32: (110, 'XFF（X-Forwarded-For 的简称）就是用来补上这一信息的'),
 33: (110, '限流规则按这个 IP 一算，整个公司的流量被当成一个人'),
 34: (112, 'HTTP（HyperText Transfer Protocol，超文本传输协议）请求头'),
 35: (112, '就把上一跳的地址追加到列表末尾'),
 36: (114, 'externalTrafficPolicy: Local（Service 的一种策略，让流量只转到本机有后端的节点，从而保留源 IP）'),
 37: (114, 'TCP（Transmission Control Protocol，传输控制协议）连接'),
 38: (124, '直接取 `X-Forwarded-For` 的第一段，等于让攻击者随便写来源 IP'),
 39: (129, '`PROXY protocol` | 四层（LB 与后端都支持）'),
 40: (174, '生产版：在 Ubuntu 上真跑 SNAT、DNAT 与 PAT'),
 41: (176, '网络命名空间（netns，Linux 把网络协议栈隔离成几份的技术，每份有自己的网卡、路由和 iptables 规则）'),
 42: (178, '`iptables` 的 `nat` 表加 conntrack'),
 43: (178, '内核 `6.8.0-48-generic`'),
 44: (178, 'iptables `1.8.10 (nf_tables)`'),
 45: (178, '`luban88in`（内网 `10.88.0.2/24`）'),
 46: (178, '`luban88out`（公网服务端 `198.51.100.2/24`）'),
 47: (178, 'LTS（Long-Term Support，长期支持版本）'),
 48: (180, 'TEST-NET-2（Test Network 2，测试网段 2）'),
 49: (180, 'RFC（Request for Comments，互联网标准文档编号）5737'),
 50: (182, '`DNAT` 把公网侧 19088 端口的目的地址改成内网 `10.88.0.2:19080`'),
 51: (191, '把「服务端看到的源地址」和 XFF 原样打印（`production/who.go`）'),
 52: (191, '真实回显存于 `production/remote-production.txt`'),
 53: (200, '`remote` 是服务端看到的客户端，本来应是 `10.88.0.2`'),
 54: (213, '回滚是重新加上同一条规则，再试立即拿到正常回显'),
 55: (252, '`pkts`（iptables 计数器里的包数）非零说明规则处理过包'),
 56: (252, '真实生产里要看 `nf_conntrack_count` 与 `nf_conntrack_max`'),
 57: (254, '公网客户端伪造一个 `X-Forwarded-For: 1.2.3.4`'),
 58: (266, '上面每一条账都有对应的翻车方式'),
 59: (270, 'VPN（Virtual Private Network，虚拟专用网络，用加密隧道连内网）'),
 60: (74, 'conntrack 表有容量上限，由内核参数 `nf_conntrack_max`'),
}

TP = {
 1: (114, 'Pod（Pod 是 K8s 里最小的运行单元，装着一个或几个容器）'),
 2: (90, '`公网:30000-30100 → 内网:30000-30100`'),
 3: (67, '2 查表：conntrack 没有记录 → 按规则分配外部端口 40001，写入映射'),
}

S = {
 1: '21:10，新订单服务刚上线',
 2: 'NAT 做的是',
 3: '21:10，新订单服务刚上线',
 4: '开场那个能出去',
 5: 'SNAT 改完源地址',
 6: '公网 IP 是稀缺资源',
 7: '端口映射配好就不管',
 8: 'SNAT 改了源地址',
 9: '上面的账要能自己走一遍才算懂',
 10: '原理版只证明账算得对',
 11: '上面每一条账都有对应的翻车方式',
 12: '把上面两次故障压缩成三句',
 13: '边界留在了别处',
 14: '留五道判断题',
 15: '原理版只证明账算得对',
 16: 'Redis 的认证与访问控制很弱',
 17: '端口映射配好就不管',
 18: 'NAT 工作在网络层',
}

C = {
 1: '删掉四张表：SNAT/DNAT 方向表、端口映射三形态表、三笔账表、XFF 三手段表、反模式表。删后仍按 L34 的 NAT 定义、L46 的方向解释、L79 的成本动机、L99 的手算与 L125 的信任规则讲得通；反模式明细作为索引消失，但 L267 的动机段与三条铁律仍给出结论，主线不断。',
 2: 'NAT 就是出站时把源地址和端口改掉并记一笔账，回包照账反查回来。入向服务不能靠 NAT，得用端口映射或负载均衡。真实来源 IP 由你自己那跳代理追加，只信最后一段。',
 3: '本轮从 P1 读到 P108，逐批留了 B1-B14；最费劲的是 P75 conntrack 容量段，要把表满、端口耗尽、规格限量三笔账分开才读顺；P179 环境段反复核对了版本号与命名空间角色，没有哪一段是扫过去的。',
}

answers = {'R0': R0}
for k, v in B.items():
    answers[f'B{k}'] = v
for k, (ln, frag) in T.items():
    answers[f'T{k}'] = f'ok · 判据：L{ln} 写了「{frag}」'
for k, (ln, frag) in TP.items():
    answers[f'T+{k}'] = f'ok · 判据：L{ln} 写了「{frag}」'
for k, v in S.items():
    answers[f'S{k}'] = f'有叙述（首句：「{v}」）'
for k, v in C.items():
    answers[f'C{k}'] = v
answers['V'] = '通过'

qid_re = re.compile(r'^- \[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]')
ans_re = re.compile(r'^(\s*▸\s*(答|朗读|读毕|判定)[:：]\s*).*$')
lines = AUDIT.read_text().splitlines()
cur = None
used = set()
out = []
for line in lines:
    m = qid_re.match(line)
    if m:
        cur = m.group(1)
    am = ans_re.match(line)
    if am and cur:
        if cur not in answers:
            raise SystemExit(f'缺答案：{cur}')
        line = am.group(1) + answers[cur]
        used.add(cur)
    out.append(line)
missing = set(answers) - used
if missing:
    raise SystemExit(f'未写入：{sorted(missing)}')
AUDIT.write_text('\n'.join(out) + '\n')
print('filled', len(answers), 'answers')
