# -*- coding: utf-8 -*-
import re
from pathlib import Path

art='v2/L0-运行时底座/7-容器编排/7.3-Service与Ingress.md'
aud='.audit/7.3-Service与Ingress-首读-终稿-2026-12-15.md'
text=Path(art).read_text(encoding='utf-8')
lines=text.splitlines()

def cite(quote):
    for i,l in enumerate(lines,1):
        if quote in l:
            return f"ok · 判据：L{i} 写了「{quote}」"
    raise SystemExit('QUOTE NOT FOUND: '+quote[:50])

T_map={
'虚拟':'一个从集群地址池里划出来的虚拟 IP',
'开场':'周五晚上小林给一个跑在 Kubernetes',
'get pods':'`get pods` 列 Pod',
'app.example.com/api':'`app.example.com/api` 交给 API 服务',
'curl':'命令行里发 HTTP 请求的工具',
'Where':'db.Where("app = ?", "web").Find(&pods)',
'才是真相':'真正回答「现在流量该发给谁」的是 **EndpointSlice**',
'VIP':'Virtual IP，不落在任何一块网卡上的地址',
'EndpointSlice':'端点切片，K8s 用来存「这个 Service 当前有哪些后端地址」的对象',
'SEP':'`KUBE-SEP-<hash>`（Service Endpoint 链）',
'notReadyAddresses':'把未就绪地址放在 `notReadyAddresses` 里',
'nslookup':'`nslookup`（DNS 查询命令，问一个域名对应什么 IP）',
'Server:':'回答查询的 DNS 服务器地址',
'类型':'入口开在集群内还是节点上、要不要云厂商的负载均衡器，决定了五种类型',
'LoadBalancer':'云负载均衡器的公网或内网地址',
'副本':'副本即同一份服务的多个相同实例',
'ext-db':'`ext-db` 指向 `db.example.com`',
'type':'`type`（Service 的类型字段）',
'subdomain':'`subdomain`（给它用的 DNS 子域）',
'pod.cluster.local':'`pod.cluster.local` 是 Pod 记录的固定后缀',
'hostname: busybox-1':'`hostname: busybox-1`',
'web-headless...':'`web-headless...` 返回三个 Pod IP',
'转发模式':'它 watch Service 和 EndpointSlice，把变化翻译成节点上的转发规则',
'IPVS':'内核里的 IP Virtual Server，用哈希表存后端并支持多种调度算法',
'iptables-save -t nat':'`-t nat` 表示只看改地址的 nat 表',
'Pod IP:端口':'把目的地址改写成 `Pod IP:端口`',
'MARK':'给「Pod 访问自己」这类回环流量打标记',
'POSTROUTING':'包离开本机前的最后一道链',
'MASQUERADE':'把源地址改成出口网卡的地址',
'并不更快':'所以在转发这一层并没有数量级提升',
'访问不了自己':'只有 Pod 自己经 Service 访问自己不通',
'promiscuous-bridge':'让网桥进入混杂模式，所有包都收',
'No such file or directory':'没有这个文件或目录',
'ACK':'SYN-ACK（对端的应答）',
'ingressClassName':'它告诉 apiserver 这条规则归哪个控制器管',
'pathType':'每个 path 用 `pathType` 说明匹配方式',
'/apiv2':'但不会匹配 `/apiv2` 这种拼在一起的路径',
'tls.key':'`tls.key` 私钥',
'location':'`location`（按路径分流）',
'ADDRESS':'`ADDRESS` 列是入口地址',
'host + path → Service → Endpoint':'把 `host + path → Service → Endpoint` 翻成 `nginx.conf`',
'api-ok':'`/api` 返回 `api-ok`',
'重试':'重试（失败后再发一次请求）',
'SERVICES':'KUBE-SERVICES（Service 流量的入口链）',
'README':'该目录的 README 写了跑法、真实输出和会漂的字段',
'kindest/node:v1.31.0':'节点镜像 `kindest/node:v1.31.0`（K8s v1.31.0）',
'd73-demo':'自建命名空间 `d73-demo`',
'web-np':'`web-np`（NodePort 30080）',
'Service':'Service 是「一个稳定的虚拟 IP + 一组随时变化的 Endpoint」',
'port: 80':'`Service` 的 `port: 80` 是入口端口，`targetPort: 80` 对应容器 `containerPort: 80`',
'None':'`web-headless` 的 `CLUSTER-IP` 列是 `None`',
'EXTERNAL':'`EXTERNAL-IP` 列（`kubectl get svc` 输出里给外部地址留的列）',
'ConfigMap':'ConfigMap（K8s 里存非敏感配置、可挂进容器的对象）',
'app.example.com/ → web':'`app.example.com/ → web`',
'/healthz':'一个指向 `/healthz` 的 readinessProbe',
'失败路径二':'把 `ingressClassName` 写成集群里不存在的 `nginx-typo`',
'不在':'入口找不到后端的 Service，返回 503',
'kind delete cluster --name d73local':'再执行 `kind delete cluster --name d73local` 把节点容器回收',
'铁律':'把上面的排障顺序和设计取舍压缩成三句话',
'terminationGracePeriodSeconds':'`terminationGracePeriodSeconds`（给 Pod 的退出宽限期）',
}
B_map={
1:'开场讲小林升级镜像后三个 Pod 换 IP，走 Service 名的调用方正常、写死 Pod IP 的脚本超时，再引出 Ingress 404 与 GORM 搭桥。',
2:'交代本节边界与知识地图，开始拆 Service 三要素、ClusterIP 虚拟 IP 与 EndpointSlice 的 ready 过滤。',
3:'四步转发链、四类故障现象表、先查 EndpointSlice 再查 readiness，并说明 notReadyAddresses 与 CoreDNS 解析。',
4:'五种 Service 类型的入口与代价、ExternalName 只是 CNAME、externalIPs 的边界，以及 DNS 四类记录总览。',
5:'DNS 四种格式与 headless hostname 例子、/etc/hosts 由 kubelet 挂载，随后进入 kube-proxy 三种模式表。',
6:'eBPF 是什么，iptables 概率阶梯 1/3 与 1/2 的由来，以及 KUBE-SEP 链里 MARK-MASQ 与 DNAT 两条规则。',
7:'0x4000 标记触发 SNAT 的非对称路径、externalTrafficPolicy Local 与 sessionAffinity ClientIP 的区别。',
8:'IPVS 用 kube-ipvs0 /32 与哈希表省规则维护，不承诺转发更快，然后进入 hairpin 自访问故障。',
9:'hairpin 的两种修复模式与 cni0 提醒，接着定义 Ingress 七层路由并给出含 ingressClassName、pathType、tls 的 YAML。',
10:'生产版规则的取舍、kubectl get ingress 的 ADDRESS 列，以及四条判据与 404/503/空地址的对应关系。',
11:'控制器 watch、翻译 nginx.conf、动态更新不 reload 与默认后端，配 curl --resolve，最后讲 Ingress 表达力上限与 Gateway API。',
12:'调试三板斧顺序表、示例区指针，进入原理版：为什么固定输入不用随机数，以及 ladder 函数。',
13:'原理版两笔账的输入、手算过程、真实输出与两端一致 sha1，以及生产版环境版本钉死。',
14:'生产清单的关键 YAML 段落，标签、selector、端口与 readinessProbe 如何扣合，随后看 Pod 与 Service 真实输出。',
15:'查四条 DNS、三种 Service 各打一发、Pod hairpin 自访问与 KUBE-MARK-MASQ 规则，再读 iptables 三笔账。',
16:'解释 3/3/6 计数、概率阶梯与 NodePort SNAT 输出，再验 Ingress 的 web-ok、api-ok、404，开始失败路径。',
17:'失败路径一 readiness 不得就绪时 EndpointSlice ready=false 与 Connection refused，失败路径二 ingressClassName 错，失败路径三 503 与回滚及清理。',
18:'总结三条失败路径，收齐反模式表的可执行修法，给出三条铁律与自检说明。',
19:'自检 Q1 ClusterIP ping、Q2 滚动 502、Q3 Local 与 ClientIP、Q4 404/503 的判断。',
20:'Q5 Gateway API 的换用时机，关联块四条上下游链接，最后回到小林并压缩整节主线。',
}
S_map={
1:'周五晚上小林给一个跑在 Kubernetes',
2:'Service 是「一个稳定的虚拟 IP',
3:'周五晚上小林给一个跑在 Kubernetes',
4:'先把 Service 拆开看。',
5:'同样是「给一组 Pod 一个稳定入口」',
6:'Service 的发现能力一半在 kube-proxy',
7:'上面所有「ClusterIP 怎么变成 Pod IP」的魔法',
8:'还有一种症状很有辨识度：',
9:'Service 解决的是四层（TCP/IP 这一层）转发',
10:'Ingress 自己不干活',
11:'排障时最常见的错误不是不会查',
12:'概念讲完，回到两个最容易',
13:'原理版回答「它怎么动」',
14:'前面把转发链拆成了 Service、EndpointSlice',
15:'把上面的排障顺序和设计取舍压缩成三句话',
16:'下面五道题考的是判断，不是背定义',
17:'下面四条是本节与上下游的接缝',
18:'先看一份能直接 apply 的最小声明',
19:'回到开头的小林',
20:'先把生产版会真跑的规则记下来',
21:'Ingress 自己不干活',
}
TP=[
('小写英文','hairpin','hairpin 原意是发夹，指包掉头原路返回'),
('动作','摘除','摘除 Endpoint（把地址从就绪后端列表里拿掉）'),
('中文生造词','灰度','按权重灰度（先让一小部分流量走新版本）'),
]
C1='删掉五种类型表、四类 DNS 记录表、kube-proxy 模式表、四症状表、hairpin 表、三板斧表与反模式表后，正文靠场景段落、转发四步与手算过程仍能讲通；断的只是逐项索引，因果都写在段落里。'
C2='Service 用稳定虚拟 IP 和名字引用一组会变的就绪 Endpoint，Endpoints 才是真正的转发名单。Ingress 把域名和路径翻成 nginx.conf 交给控制器，404 查类名与被接管，503 查后端。<br>排障永远按 DNS、EndpointSlice、iptables 或控制器日志的顺序从上游往下游查。'
C3='本轮从第 1 段读到第 159 段，最费劲的是 iptables 概率阶梯的 27 条连接手算和三条失败路径回显，在概率阶梯与生产版失败路径各停一次核对行号，没有跳读或扫过去的段落。'
V='通过'

out=Path(aud).read_text(encoding='utf-8')
def repl_answer(qid, prefix, val, multiline_label=None):
    global out
    # find question line then next answer line
    pat=re.compile(r'(- \[ \] '+re.escape(qid)+r' ·.*\n\s+▸ '+re.escape(prefix)+r'[：:].*)')
    m=pat.search(out)
    if not m:
        raise SystemExit('question not found '+qid)
    line=m.group(1)
    newline=re.sub(r'(▸ '+re.escape(prefix)+r'[：:]).*', lambda mm: mm.group(1)+val, line)
    out=out.replace(line,newline,1)

# R0
repl_answer('R0','答','Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')
# B
for i,val in B_map.items():
    repl_answer('B%d'%i,'读毕',val)
# T
for qid,line in re.findall(r'^- \[ \] (T\d+) · .*?· (?:标题概念|基础词|过程动词|缩写|标识符|记号)「(.*?)」', out, re.M):
    if line not in T_map:
        raise SystemExit('missing T map '+qid+' '+line)
    repl_answer(qid,'答',cite(T_map[line]))
# T+ replace question text too
for i,(cat,term,q) in enumerate(TP,1):
    oldpat=re.compile(r'^- \[ \] T\+%d · P__ L__ · 类别（名词 / 小写英文 / 中文生造词 / 动作 / 记号）「____」\n  ▸ 答：$'%i, re.M)
    lno=next(j for j,l in enumerate(lines,1) if q in l)
    newq='- [ ] T+%d · P__ L%d · %s「%s」\n  ▸ 答：ok · 判据：L%d 写了「%s」'%(i,lno,cat,term,lno,q)
    out, n=oldpat.subn(newq,out,1)
    if n!=1: raise SystemExit('T+ not found '+str(i))
# S
for i,val in S_map.items():
    repl_answer('S%d'%i,'朗读','有叙述（首句：「%s」）'%val)
# C
repl_answer('C1','答',C1)
repl_answer('C2','答',C2)
repl_answer('C3','答',C3)
# V
m=re.search(r'(- \[ \] V · 判定（`通过` 或 `打回`；打回要写清卡在哪几条）\n  ▸ 判定：).*',out)
out=out[:m.start()]+m.group(1)+V+out[m.end():]
Path(aud).write_text(out,encoding='utf-8')
print('filled',aud)
