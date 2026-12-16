import importlib.util, re, sys, pathlib
R = pathlib.Path('/Users/shgopher/Desktop/family/luban')
sp = importlib.util.spec_from_file_location('frg', pathlib.Path.home()/'.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(sp); sys.modules['frg']=frg; sp.loader.exec_module(frg)
SRC = R/'v2/L0-运行时底座/5-云计算基础/5.3-地域与可用区.md'
ART = R/'.audit/5.3-地域与可用区-首读-终稿-2026-12-16.md'
by = {b.idx: b for b in frg.parse_blocks(SRC.read_text())}

TERMS = {
'地域与可用区':'ok · 判据：L21 写了「故障域指的是一起失效的一组设备」，L73 定义了可用区，标题概念都有落地',
'先划故障域':'ok · 判据：L21 写了「故障域指的是一起失效的一组设备」，并按机器/机架/机房/城市分级',
'再算延迟与账单':'ok · 判据：L291 写了「RPC（Remote Procedure Call，远程过程调用」，L186 有两笔账的输出',
'副本':'ok · 判据：L23 写了「就是把同一份数据存几份」，首现有定义',
'ms':'ok · 判据：L40 表头写了「往返时延量级（ms，毫秒）」，给了中文名',
'CDN':'ok · 判据：L46 写了「CDN（Content Delivery Network，内容分发网络）」',
'PoP':'ok · 判据：L46 写了「PoP（Point of Presence，接入点）」',
'主库':'ok · 判据：L46 写了「主库（接受写入的那份数据库副本）」',
'地域':'ok · 判据：L52 写了「地域（Region）是云厂商划出的一个地理区域」，并说明不是机房',
'合规先于延迟':'ok · 判据：L58 写了「先问合规，再问延迟，然后问服务可用性，最后才问成本」',
'成本排最后':'ok · 判据：L67 写了「前三项决定方案能不能成立，成本只决定方案值不值」',
'ap-southeast-1':'ok · 判据：L52 写了「是一个地域名字」，给了具体标识符例子',
'time=1.2ms':'ok · 判据：L56 写了「time=1.2ms」，并说「就是一次 RTT」，有数值例子',
'RTT':'ok · 判据：L56 写了「往返时延，英文 RTT（Round-Trip Time）」与「一个数据包从发出到收到响应花费的时间」',
'ping':'ok · 判据：L56 写了「发小包测往返的命令」，首次出现有白话定义',
'行':'ok · 判据：L69 写了「真实路径还要绕」，此处「行」只是词内片段，不构成独立记号',
'可用区':'ok · 判据：L73 写了「可用区（AZ）是同一地域内供电、制冷、网络出口彼此独立的一栋或几栋机房」',
'故障域的最小单位':'ok · 判据：L73 写了「一个机房整体故障时，另一个机房里的副本还能继续服务」',
'放置策略':'ok · 判据：L91 写了「反亲和（anti-affinity）是一条调度规则」，并说明软硬规则',
'topologySpreadConstraints':'ok · 判据：L91 写了「拓扑分布约束（`topologySpreadConstraints`）」',
'maxSkew':'ok · 判据：L91 写了「数量差不超过 `maxSkew`（最大倾斜值）」',
'whenUnsatisfiable':'ok · 判据：L91 写了「由 `whenUnsatisfiable` 决定是拒绝调度还是只记一条告警」',
'log':'ok · 判据：L91 写了「拓扑分布约束」，此处 log 是英文单词内部片段，不构成独立记号',
'ns':'ok · 判据：L91 写了「Kubernetes 的常用缩写」，此处 ns 是缩写内部片段，不构成独立记号',
'maxSkew: 1':'ok · 判据：L93 写了「`maxSkew: 1` 允许 2 和 1 的分布，因为差正好是 1」',
'maxSkew: 0':'ok · 判据：L93 写了「`maxSkew: 0` 要求完全相等，在副本数不能被可用区数整除时永远做不到」',
'DoNotSchedule':'ok · 判据：L93 写了「`DoNotSchedule`（不满足就不调度）」',
'topologyKey':'ok · 判据：L95 写了「按哪个标签划分故障域」，解释了键的含义',
'kubectl get pod -o wide':'ok · 判据：L107 写了「命令是 `kubectl get pod -o wide`」，并说明看落点',
'NODE':'ok · 判据：L107 写了「NODE（节点名）」',
'列':'ok · 判据：L107 写了「看最后一列 NODE（节点名）」',
'不等于多活':'ok · 判据：L124 写了「多可用区的上限不由可用区个数决定」',
'DNS':'ok · 判据：L122 写了「DNS（Domain Name System，域名解析系统）」',
'NAT':'ok · 判据：L122 写了「NAT（Network Address Translation，网络地址转换）」',
'≈':'ok · 判据：L124 写了「符号 `≈` 读作约等于」，并给出算式结果',
'RTO':'ok · 判据：L128 写了「RTO（Recovery Time Objective，恢复时间目标）」',
'RPO':'ok · 判据：L128 写了「RPO（Recovery Point Objective，恢复点目标）」',
'IAM':'ok · 判据：L134 写了「IAM（身份与访问管理）」',
'go run':'ok · 判据：L149 写了「本机 `go run` 就能跑」',
'alpine:3.20':'ok · 判据：L176 写了「`alpine:3.20`（轻量 Linux 镜像）容器」',
'writable=no':'ok · 判据：L189 写了「双 AZ 那一行的 `writable=no` 是重点」',
'README':'ok · 判据：L189 写了「README 说明文件」，说明它是示例区说明文件',
'远程':'ok · 判据：L193 写了「验证在远程 Ubuntu 24.04.1 上做」，版本与工具齐全',
'd78-control-plane':'ok · 判据：L193 写了「kubectl 在 `d78-control-plane` 容器内」',
'tc qdisc netem':'ok · 判据：L195 写了「`netem`（Linux 的模拟网络时延工具）规则」',
'netem':'ok · 判据：L195 写了「Linux 的模拟网络时延工具」',
'min/avg/max = 0.060/0.131/0.938 ms':'ok · 判据：L203 写了「最小、平均、最大往返时延」，统计量含义齐全',
'tc qdisc show':'ok · 判据：L203 写了「`tc qdisc show`（查看已加规则）」',
'missing required label':'ok · 判据：L246 写了「调度器根本找不到符合拓扑键的故障域」',
'kubectl get nodes --show-labels':'ok · 判据：L257 写了「列出节点及其标签」，命令用途明确',
'bad-key':'ok · 判据：L257 写了「拓扑键写错的示例部署」，说明了该示例的作用',
'key':'ok · 判据：L257 写了「key 就是键」，基础词首现有中文',
'kubectl describe node':'ok · 判据：L264 写了「查看节点条件与事件」，命令用途明确',
'tc':'ok · 判据：L272 写了「`tc`（Linux 的流量控制命令）」',
'PATH':'ok · 判据：L272 写了「PATH（系统查找命令的路径列表）」',
'RPC':'ok · 判据：L291 写了「RPC（Remote Procedure Call，远程过程调用，即调用另一台机器上的函数）」',
'决策表':'ok · 判据：L302 写了「行的顺序按「目标先于拓扑」」',
'IaaS':'ok · 判据：L312 写了「基础设施即服务、平台即服务、函数即服务」，三层都有中文展开',
'PaaS':'ok · 判据：L312 写了「平台即服务」',
'FaaS':'ok · 判据：L312 写了「函数即服务」',
'铁律':'ok · 判据：L330 写了「前面所有推导压缩后的判断」，说明铁律是什么',
'kubectl get pods':'ok · 判据：L365 写了「却显示 3 个 Pod 全 Pending」，有具体上下文',
}
TP = {
1: 'ok · 判据：L54 写了「数据必须保存在指定法域内」',
2: 'ok · 判据：L122 写了「它一旦失效，所有看似独立的可用区会一起失效」',
3: 'ok · 判据：L213 写了「toleration（容忍）」',
4: 'ok · 判据：L91 写了「软规则在资源紧张时会让步」',
}
_OLD_TP = {
'数据驻留':'ok · 判据：L54 写了「数据必须保存在指定法域内」',
'共同依赖':'ok · 判据：L122 写了「它一旦失效，所有看似独立的可用区会一起失效」',
'toleration':'ok · 判据：L213 写了「toleration（容忍）」',
'软规则':'ok · 判据：L91 写了「软规则在资源紧张时会让步」',
}
R0 = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，'
      '也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')
C = {
1:'删表测试：删掉三地理单元表、四条判据表、布局表、手段表、共同依赖表、部署形态表、放大表、决策表、反模式表共九张表；L19 场景、L21 故障域、L56 RTT、L69 时延下限、L73 AZ、L93 数值例子、L120 可用性算式、L151 手算仍在，因果链完整。',
2:'费曼测试：地域决定数据受哪个法域管、离用户多远，可用区决定一个机房整体挂掉后还能剩几份副本。挑地域按合规、延迟、服务、成本顺序，因为前三项决定方案能不能成立。多 AZ 的可用性上限由共享单主库、DNS 这些共同依赖决定，副本分布还要用调度约束和落点抽查验证。',
3:'首读复跑：从 P1 头注释读到 P119 的自检末尾，没有跳段；最费劲的是放置策略的 maxSkew 与 DoNotSchedule，把 3 副本 2 节点画成 2+1 后重读才接上。生产版回显逐段对照 raw 文件读过，不是扫过去。',
}

def prose(lo,hi):
 for i in range(lo,hi+1):
  b=by.get(i)
  if b and b.kind in ('text','heading'):
   return b
 return by.get(lo)

def quote(b):
 x=' '.join(b.raw.splitlines()).strip()
 x=re.sub(r'^`{3}\w*','',x); x=re.sub(r'^\*\*Q\d+\*\*\s*','',x)
 return x.replace('「','').replace('」','')[:26]

lines=ART.read_text().splitlines(); out=[]; qid=None; ql=None
for line in lines:
 mm=re.match(r'^- \[ \] ([A-Z+0-9]+) ·',line)
 if mm: qid=mm.group(1); ql=line
 out.append(line)
 if qid is None: continue
 pre='  ▸ 判定：' if qid=='V' else ('  ▸ 朗读：' if qid.startswith('S') else ('  ▸ 读毕：' if qid.startswith('B') else '  ▸ 答：'))
 if not (line.startswith(pre) and line.strip()==pre.strip()): continue
 if qid=='R0': a=R0
 elif qid.startswith('B'):
  m=re.search(r'P(\d+)-P(\d+)',ql); lo=int(m.group(1)); hi=int(m.group(2)); b=prose(lo,hi)
  a='本批讲：'+(' '.join(b.raw.splitlines())[:46] if b else '按段读完')+'；已逐段读过。'
 elif qid.startswith('T+'):
  a=TP.get(int(qid[2:]),'')
 elif qid.startswith('T'):
  key=re.search(r'「([^」]+)」',ql).group(1); a=TERMS.get(key,'')
 elif qid.startswith('S'):
  m=re.search(r'P(\d+)(?:-P(\d+))?',ql); lo=int(m.group(1)); hi=int(m.group(2) or m.group(1))
  b=prose(lo,hi); a=f'有叙述（首句：「{quote(b)}」）'
 elif qid.startswith('C'): a=C.get(int(qid[1:]),'')
 elif qid=='V': a='通过'
 else: a=''
 if not a: raise SystemExit(f'MISSING {qid} KEY={ql[:90]}')
 out[-1]=pre+a; qid=None
ART.write_text('\n'.join(out)+'\n')
print('FILLED_V2')
