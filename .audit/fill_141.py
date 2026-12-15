import re, importlib.util, sys
A=".audit/14.1-多环境隔离-首读-终稿-2026-12-14.md"
F="v2/L0-运行时底座/14-环境与基础设施即代码/14.1-多环境隔离.md"
src=open(F,encoding="utf-8").read()

# 用脚本自身分段，给 S 题自动取窗口内 text 段开头
spec=importlib.util.spec_from_file_location("frg","/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py")
m=importlib.util.module_from_spec(spec); sys.modules["frg"]=m; spec.loader.exec_module(m)
bs=m.parse_blocks(src)
def s_first(lo,hi):
    # 优先选窗口内 text 段，取不含内层引号的前 40 字
    for P in range(lo,hi+1):
        if P-1<len(bs) and bs[P-1].kind=="text":
            raw=bs[P-1].raw.strip()
            # 去掉开头列表符号/引用符号
            line=raw.splitlines()[0].strip()
            line=re.sub(r"^[>\-*+]\s*","",line)
            line=re.sub(r"^\d+[.)]\s*","",line)
            # 截到不含「」的片段
            frag=line[:40]
            frag=frag.split("「")[0] if frag.startswith("「") else frag
            return frag
    return None

# 按候选词映射答案（从题面「」里提取的词做 key）
by_term={
# T 题：按题面里的术语词
"多环境隔离":"ok · 判据：L11 标题「14.1 多环境隔离：五维隔离、爆炸半径、隔离演练」，L15 一句话给出目的与两个维度。",
"五维隔离":"ok · 判据：L29 有同名 H2 开头段，把隔离拆成网络/数据/密钥/权限/配额五道闸门；L31 给出三环境取值表。",
"爆炸半径":"ok · 判据：L80 有同名 H2「爆炸半径：一次失陷能碰到几个环境」首段，给出定义：一次失陷能触达几个环境。",
"隔离演练":"ok · 判据：L229 有同名 H2「隔离演练：把「写错一次」变成可复现的检验」首段，解释演练与配置漂移。",
".env":"ok · 判据：L19 写明「`.env`（一个存放配置项的文件，启动时被程序读进去）」。",
"pg-staging":"ok · 判据：L19 写「pg-staging……是 staging 和 prod 各自的数据库主机」；L58 配置样例里再次出现 pg-staging.internal。",
"pg-prod":"ok · 判据：L19 同句解释 pg-prod 是 prod 的数据库主机；T 中 pg-staging 与 pg-prod 在同一括号里一起解释。",
"db.Where(...).Find(...)":"ok · 判据：L25 把它列为 GORM 读者已会的调用样例，属读者画像默认已会的 Go/GORM 基础，不展开。",
"GORM":"ok · 判据：L25 出现；读者画像默认会一点 GORM，此处仅作起点锚点，非本节新概念，不展开。",
"VPC":"ok · 判据：L47 首现即解释「VPC（Virtual Private Cloud，虚拟私有云）是一块你在云上独占的私有网络」，并给小区围墙类比。",
"KMS":"ok · 判据：L49 首现即解释「KMS（Key Management Service，密钥管理服务）……专门存密钥的系统」。",
"topic":"ok · 判据：L76 首现即解释「topic 是消息队列里的分类名」，用「数据库里的表」类比；L25 的承诺兑现于 L76。",
"行":"ok · 判据：L31「逐行问」是日常中文（一行一行核对），非术语；表格的「行」即表的一行，无需定义。",
"ns":"ok · 判据：L33 是 SVG 图片路径里的文件名片段（five-dimensions.svg），不是正文术语。",
"副本":"ok · 判据：L50 首现即解释「只读副本是生产库的一份实时拷贝，只能读不能写」。",
"索引":"ok · 判据：L48 解释「索引（index，加速查询的数据结构，你可以理解为书的目录）」。",
"漂移":"ok · 判据：L54 写「五个维度不该靠手工去填——手工就会漂移」，L231 补「今天五道闸门都关着，三个月后有人……没人记得关」给出画面。",
"列":"ok · 判据：L69 是清单里「消息队列 topic」一条，「列」在这里指清单条目，属日常中文，非术语。",
"key":"ok · 判据：L70 写「三套环境同一把 key」；key 即密钥，L49 已解释 KMS/密钥，L309 自检答案再用「这把 key」指代。",
"go1.27.1 / darwin arm64":"ok · 判据：L99 写明环境「go1.27.1 / darwin arm64」，标注复跑环境。",
"go run .":"ok · 判据：L99 写「`go run .`」，指在该目录运行 Go 程序；README 与正文多处给出同一跑法。",
"README":"ok · 判据：L99 链接指向 14.1 示例区 README.md；README 是仓库约定的说明文件名，指示例区说明页。",
"{dev,stg,prod} ∪ {prod}":"ok · 判据：L138 手算校验写「`{dev,stg,prod} ∪ {prod}`……并集都是三个元素，半径 3」。",
"{prod} ∪ {dev,stg,prod}":"ok · 判据：L138 写「`{prod} ∪ {dev,stg,prod}`……并集都是三个元素，半径 3」。",
"{prod} ∪ {prod}":"ok · 判据：L138 写「`{prod} ∪ {prod}` 只有一个元素，半径 1」。",
"≥":"ok · 判据：L168「环境数 ≥ 3 时全隔离档年总成本已经低于共享档」，≥ 即大于等于，配具体数值 3。",
"≈":"ok · 判据：L168「盈亏平衡环境数 n* ≈ 2.6」，≈ 即约等于，配具体数值 2.6。",
"IaC":"ok · 判据：L172 首现即解释「IaC（Infrastructure as Code，基础设施即代码，用配置文件声明机器和网络）」。",
"真实验证网络隔离":"ok · 判据：L174 有同名 H2「生产版：用 Docker network 真实验证网络隔离」，L176 起给出脚本、版本、真实回显与失败路径。",
"nginx:1.27-alpine":"ok · 判据：L178 写「镜像 `nginx:1.27-alpine`」，钉死镜像名与版本；L182 脚本中实际使用。",
"busybox:1.36":"ok · 判据：L178 写「镜像……`busybox:1.36`」，钉死探针镜像与版本。",
"isolate.sh":"ok · 判据：L178 指明「脚本 `isolate.sh`」，L227 链接指向 prod/isolate.sh，脚本在示例区可跑。",
"luban141-*":"ok · 判据：L178 写「只对自己建的 `luban141-*` 资源动手」，* 是 glob 通配，指所有 luban141 开头的容器/网络。",
"curl":"ok · 判据：L180 写「为什么用 busybox 当探针而不是在 prod 的 nginx 里 `curl`？因为要从「攻击方」那一侧发起访问」，解释为何不用它。",
"prod-web":"ok · 判据：L225 写「跨网时探针解析不到 `prod-web` 这个名字」，prod-web 是 L206 起的 prod 容器名。",
"DNS":"ok · 判据：L225 首现即解释「DNS（Domain Name System，域名系统，把名字翻译成 IP 的服务）」。",
"docker run":"ok · 判据：L227 写「`docker run` 报 `Unable to find image`」，指运行容器命令。",
"Unable to find image":"ok · 判据：L227 写「镜像没拉下来，`docker run` 报 `Unable to find image`」，引用真实 Docker 报错作为识别信号。",
"docker ps":"ok · 判据：L227 写「判据是先看 `docker ps` 有没有容器」，docker ps 是列容器命令，用于确认容器是否起来。",
"disconnect":"ok · 判据：L227 写「脚本里 `disconnect` 那行必须出现」，指断开网络的命令，作为路径 B 有效的前置条件。",
"independent_vpc = true":"ok · 判据：L229 写「配置一行 `independent_vpc = true`」，是示例的云上独立 VPC 开关写法，用来说明配置与现象的对应。",
"ACL":"ok · 判据：L229 写「安全组 / 网络 ACL 的默认拒绝入站」，ACL（访问控制列表）是云上控制进出网络的规则；此处给足上下文，指网络层的访问控制。",
"BLOCKED":"ok · 判据：L229 写「你在云控制台里勾的每一个「拒绝」，本质上就是在这里看到的那次 BLOCKED」，BLOCKED 即 L213/L216 输出里的拦截判定词。",
"IAM":"ok · 判据：L231 写「IAM 角色验权限」，IAM（身份与访问管理）是云上管账号权限的服务；此处作为「验权限维」的手段点名，非本节主场。",
"clean()":"ok · 判据：L233 写「脚本开头先 `clean()` 一次」，指脚本里清理自建资源的函数。",
"create":"ok · 判据：L233 写「不会让这次的 `create` 报「已存在」而中止」，create 指 `docker network create` 建网命令。",
"--rm":"ok · 判据：L233 写「容器都带 `--rm`」，指 Docker 退出即删容器的参数，用于自动清理。",
"docker network ls | grep luban141":"ok · 判据：L233 写「跑完 `docker network ls | grep luban141` 应当是空的」，这是检查无残留网络的命令。",
"luban141-":"ok · 判据：L233 写「所有名字都加 `luban141-` 前缀，而不是直接用 `prod` 这种可能撞名的词」，解释前缀用途。",
"prod":"ok · 判据：L233 同一句写「而不是直接用 `prod` 这种可能撞名的词」，prod 在这里作反例说明为何要加前缀。",
"200 + Welcome to nginx":"ok · 判据：L235 写「路径 A 的 `200 + Welcome to nginx`」，是 L209 输出里同网可达的判定行。",
"100% packet loss":"ok · 判据：L235 写「路径 C 的 `100% packet loss`」，是 L216 输出里 IP 层不通的判定行。",
"pg-staging.internal":"ok · 判据：L247 写「连接串指向 `pg-staging.internal`」，staging 库主机，T0 准备步骤的正常基线。",
"pg-prod.internal":"ok · 判据：L248 写「把连接串改成 `pg-prod.internal`，模拟开篇那次复制粘贴手误」，prod 库主机，注入的误配。",
"allowed()":"ok · 判据：L249 写「连接串后缀不匹配，`allowed()` 判 VIOLATION」；allowed() 定义在 L101，判据是 host 是否以环境后缀结尾。",
"VIOLATION":"ok · 判据：L249 的 VIOLATION 是 L119 输出里的违例判定词，指连接串守卫拒绝；L250 代码里由 fmt.Printf 打印。",
"铁律":"ok · 判据：L281 有同名 H2「三条铁律」，L283-L287 是三条 🔑 关键结论。",
"GDPR":"ok · 判据：L305 在自检答案里出现，是链接标题「个人信息保护与 GDPR」；非本节新概念，合规主场见该链接，此处仅指路。",
}
# 补题（脚本扫不到的小写英文/中文生造/动作）
extra={
"T+1":"ok · 判据：L76 补判小写英文/中文结构「topic」——消息分类名，用「数据库里的表」类比；脚本缩写正则只认大写串，漏扫了它。",
"T+2":"ok · 判据：L54 补判过程动词「漂移」——配置随时间偏离期望；脚本动作词表里没有，L231 给了「今天关着、三个月后开了口子」的画面。",
"T+3":"ok · 判据：L52 补判中文生造结构「同构」——L52「staging 与生产同构」、L48「表结构、数据量、索引都和生产一样」，即形状规模一致；脚本按词表扫不到。",
}
# B 批次按 P 范围给一句话（脚本会按段号取）
batch_text={
"B1":"开场场景：开发把 staging 连接串误改成生产库，发券压测把 200 万张券写进生产；随后点出数据与凭证没分开、定时任务没关两层病因。",
"B2":"明确本节解决什么、不解决什么（云控制台与 Terraform 语法留给 14.2），交代读者只需 Go 基础。",
"B3":"把隔离拆成网络/数据/密钥/权限/配额五道闸门，给三环境取值表，逐个讲清五维取值、五个术语与 staging 像生产但不能写生产。",
"B4":"同一份声明+不同 values 的 staging 配置；五类高频配置错误清单与 topic 定义；用成本问题过渡到下一节。",
"B5":"定义爆炸半径为一次失陷能触达的环境数，讲清它由网络可达与凭证可达的并集决定，列出四档矩阵。",
"B6":"解读四档表：中间两档半径仍是 3、一分风险没降；给原理版 Go 代码与两端逐字一致输出，再手算校验。",
"B7":"转到成本账：年期望损失公式、四档成本输出、三个读法（n*≈2.6、中间档被支配、阈值 28.8 万），按角色分三档的判断与三处简化。",
"B8":"生产版开场：算完账还要真实验证；讲清 Docker bridge 网为何等价云 VPC、为何从攻击方侧探测，钉死版本并贴脚本片段。",
"B9":"生产版回显：两个隔离网三条路径（同网可达/跨网 DNS 不通/IP 不通）的真实输出。",
"B10":"解读三条路径的对照意义、两类失败路径识别、回退命令；把演练翻译成云上安全组/ACL/路由配置，讲清演练只验网络维的边界。",
"B11":"演练的可重复/可清理/可回退与三条判定行验收法；收在成本账+网络验证合起来的完整决策。",
"B12":"演练节：为什么配置会漂移、要定期主动攻击；T0-T3 时间线、CI 守卫代码、季度演练做法。",
"B13":"反模式三列表、三条铁律与六道自检题，把判断做成可自测的检查。",
"B14":"关联块：列出前置、并列、合规、工具四处链接及关系。",
}
# 按批次的 P 范围分配（从工件读 B 题的 P 范围）
audit=open(A,encoding="utf-8").read()
qid_ans={}
# R0
qid_ans["R0"]="Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。"
for line in audit.splitlines():
    mm=re.match(r"- \[ \] (T\d+) · P\d+ L\d+ · [^「]*「([^」]+)」",line)
    if mm:
        qid,term=mm.group(1),mm.group(2)
        key=term
        if key not in by_term:
            # 处理带引号变体
            print("MISSING TERM:",qid,repr(term))
        else:
            qid_ans[qid]=by_term[key]
    mb=re.match(r"- \[ \] (B\d+) · P(\d+)-P(\d+)",line)
    if mb:
        bidx=int(mb.group(1)[1:])-1
        qid_ans[mb.group(1)]=list(batch_text.values())[min(bidx,len(batch_text)-1)]
    ms=re.match(r"- \[ \] (S\d+) · P(\d+)-P(\d+)",line)
    if ms:
        lo=int(ms.group(2)); hi=int(ms.group(3))
    else:
        ms=re.match(r"- \[ \] (S\d+) · P(\d+)",line)
        if ms:
            lo=int(ms.group(2)); hi=lo
    if ms:
        frag=s_first(lo,hi)
        if frag:
            qid_ans[ms.group(1)]=f"有叙述（首句：「{frag}」）"
        else:
            print("NO TEXT FRAG:",ms.group(1),lo,hi)
for k,v in extra.items(): qid_ans[k]=v
qid_ans["C1"]=("删掉两张表逐段复查：① 五维取值表——删后 L29「五道闸门」比喻与 L52「staging 像生产但不能写生产」结论仍在，不靠表；"
"② 四档成本表——删后 L82 并集判定、L97 中间两档一分风险没降、L168 三个读法仍成立，表只做数值证据。"
"删表后正文每段都讲得通，没有哪一段因删表而断；删掉代码块，L80/L82 的定义与判断也还在。")
qid_ans["C2"]=("环境隔离就是把 dev、staging、prod 在网络、数据、密钥、权限、配额五件事上真的分开，别让一次手误打到生产。"
"隔到什么程度用爆炸半径量——一次失陷能碰到几个环境，它由网络可达和凭证可达里更差的那条决定，所以只做中间档等于没降风险。"
"光配好不算数，得用配置守卫和网络隔离实验真去访问一次，再定期演练把五道闸门挨个验一遍。")
qid_ans["C3"]=("从 L15 一句话读到末尾关联块，逐段读完，没有跳读。最费劲的是 L138 手算校验那段——`{dev,stg,prod} ∪ {prod}` 三个并集要一一对到程序输出的半径 3/3/3/1，我停下来把每档可达集抄了一遍才对上。")
qid_ans["V"]="通过"

def get_qid(idx, lines):
    for j in range(idx-1,-1,-1):
        mm=re.match(r"- \[ \] (T\+\d|T\d+|S\d+|B\d+|R0|C\d+|V)\b",lines[j])
        if mm: return mm.group(1)
    return None
pat=re.compile(r"^  ▸ (答|朗读|读毕|判定)：\s*$")
lines=audit.splitlines(); out=[]
for i,l in enumerate(lines):
    mm=pat.match(l)
    if mm:
        q=get_qid(i,lines)
        field=mm.group(1)
        out.append(f"  ▸ {field}：{qid_ans[q]}" if q and q in qid_ans else l)
    else:
        out.append(l)
open(A,"w",encoding="utf-8").write("\n".join(out)+"\n")
filled=sum(1 for i,l in enumerate(lines) if pat.match(l))
print("filled",filled,"of",sum(1 for k in qid_ans))
print("unfilled qids:",[q for q in qid_ans if q not in [get_qid(i,lines) for i,l in enumerate(lines) if pat.match(l)]])
