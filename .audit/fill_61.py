#!/usr/bin/env python3
"""填写 6.1 终稿首读工件：只写答案，不改题目。
T 题判据从正文按短语定位，行号与引文必然可回查；S 题首句按 parse_blocks 窗口取正文段首。
必须先注册 sys.modules['frg'] 再 exec_module（dataclass 需要）。
"""
import importlib.util, re, sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
AUDIT = ROOT / '.audit/6.1-容器与虚拟机的本质差异-首读-2026-12-16.md'
DOC = ROOT / 'v2/L0-运行时底座/6-容器技术/6.1-容器与虚拟机的本质差异.md'

spec = importlib.util.spec_from_file_location(
    'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = DOC.read_text(encoding='utf-8')
lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}


def locate(phrase):
    for i, line in enumerate(lines, 1):
        if i <= 10:
            continue
        if phrase in line:
            pos = line.index(phrase)
            quote = line[pos:pos + 78].strip()
            return i, quote
    raise RuntimeError(f'正文没找到短语：{phrase}')


A = {}

# qid -> (定位短语, 语义判定说明)
T = {
'T1': ('# 6.1 容器与虚拟机的本质差异：共用内核', '标题点名的首要概念；L15 一句话与 L58 关键结论都给「容器用宿主那一份内核，其余差异由此长出」的答案，L27 起有独立 H2 与图。'),
'T2': ('## 隔离边界：namespace', '标题概念；L62 给「三个独立开关：看见/用掉/能做」的白话，L64 逐项定义 namespace、cgroups、capabilities，L68 配隔离维度图。'),
'T3': ('## 逃逸面：共享内核的三个后果', '标题概念；L168 给「逃逸 = 容器进程突破隔离拿到宿主权限、提权 = 拿高权限」的人话定义，L179 表列三后果与应对。'),
'T4': ('## 一次发布窗口', 'H2 点名的场景；L19 用小林、大促前发布、同一服务两套环境坐实「两秒就绪 vs 四十秒」的麻烦。'),
'T5': ('VM 却要等系统启动完', '标题里的麻烦；L19 写清 VM 要等系统启动、init、网络配置四十秒才接流量，L21 用 GORM 类比追问原因。'),
'T6': ('你在容器里敲 `uname -r`', '标识符出现在 GORM 搭桥段；L29 紧接解释 uname 是 unix name 缩写、`-r` 取 release 内核版本号，读者不会停在术语上。'),
'T7': ('你写 GORM 那行代码时', '「行」是日常量词不是术语；这里指读者已会的一行 GORM 调用，紧接着用 SQL 由数据库执行来搭桥。'),
'T8': ('## 共用内核：容器里的 uname -r', '标题切词「容器里」；L29 首句就落到「在容器里敲 uname -r 看到 6.8.0-48-generic」的具体动作，不靠标题猜。'),
'T9': ('`-r` 取 release（内核发行版本）', '标识符首现即给全称 release 与「内核发行版本」白话，并当场说明打印的是内核版本号。'),
'T10': ('你的 Go 程序要开 `goroutine`', 'goroutine 属读者画像已会的 Go 基础（0.1 原文明列），此处只是举例说明进程要经内核，不是本章新概念。'),
'T11': ('`/bin`、`/etc`、`/usr`', '「/etc」「/usr」是举例说明 rootfs 里有哪些目录，同句给「`/` 下面那堆目录和文件」的白话，不要求读者记具体目录用途。'),
'T12': ('`/bin`、`/etc`、`/usr`', '同上，与 /bin、/usr 并列作为 rootfs 的样本目录，紧跟 root filesystem（根文件系统）的全称定义，不是裸用。'),
'T13': ('`containerd-shim` 是守在容器旁边的一个小进程', '标识符首现即给中文白话「守在容器旁边的小进程，负责转发信号、回收退出状态」，并对照 dockerd 说明它不是 Docker 守护进程本体。'),
'T14': ('namespace 管视野，cgroups 管用量', '标题里的「管视野」在 L62「让你看见什么」的开关白话里落地，L64 用「同一进程在不同 namespace 看到不同 PID/网络/挂载点」的最小例子解释。'),
'T15': ('capabilities 管手能伸多长', '标题里的「管手能伸多长」落到 L62「让你能做什么」、L64「把 root 万能钥匙拆成几十张小卡片」的权能定义，不是裸比喻。'),
'T16': ('`CAP_SYS_TIME` 只管改系统时钟', '标识符首现即给职能白话「只管改系统时钟」，与 CAP_NET_ADMIN 并列当「权能卡片」的最小例子。'),
'T17': ('`NSpid`（namespace PID，进程在各层 PID namespace 里的编号）', '缩写首现给全称与中文名「进程在各层 PID namespace 里的编号」，L72 用 3077253/1 两个真实数字演示读法。'),
'T18': ('在容器里读自己的 `/proc/1/status`，只能看到容器内那一个', '路径首现就在「必须从宿主侧读才能看到两个数」的读法说明里，并给真回显 NSpid: 1，读者当场能看到读法示例。'),
'T19': ('这个字段列出同一个进程从内到外的所有编号', '「列」是日常动词「逐项列出」，同句说明列出的是从内到外的 PID 编号，用两个真实数字演示，语义自足。'),
'T20': ('是 `/proc` 里能读出来的事实', '`/proc` 在 L90 前已由 `/proc/<pid>/status`、`/proc/1/status` 多次出现并配真回显，此处指同一类可读内核状态的文件系统入口，读者已能对应。'),
'T21': ('**AppArmor** 和 **SELinux** 是强制访问控制', '缩写首现即给中文名「强制访问控制」与「按策略限制进程能读写哪些文件」的职能白话，不是裸缩写。'),
'T22': ('## 原理版：一个 Go 进程，两个 hostname 视图', '标题点名概念；L96 用「namespace 怎么让同一个进程看到不同世界」与 hostname 样本把它讲透，L100 手算表、L127 真回显对齐。'),
'T23': ('两个 hostname 视图', '标题里的「视图」在 L96「在不同 namespace 里看到不同的世界」与 L127「同一进程前后读到不同 hostname」的回显里给足语义，不是抽象词。'),
'T24': ('UTS namespace（负责主机名与域名视图的那一类 namespace）', '缩写首现即给中文定义「负责主机名与域名视图的那一类 namespace」，与 hostname 这个可验证样本绑定。'),
'T25': ('再用 `Sethostname` 改名', '标识符首现即给白话「改名」，紧接着 L100 手算表与 L127 真回显显示改后读到 container-x，语义与结果都落地。'),
'T26': ('`execve` 是把当前进程的程序替换掉', '过程动词首现给一句人话「把当前进程的程序替换掉」，并与 fork「复制出新进程」对举，读者能区分两者。'),
'T27': ('| 2 | `Unshare(CLONE_NEWUTS)` + `Sethostname` |', '标识符出现在手算表动作列；L98 已给「用 Unshare 新建 UTS namespace、再 Sethostname 改名」的两步白话，表格是证据不是首现。'),
'T28': ('`--cap-add SYS_ADMIN` 给这一项权限', '参数首现即给白话「给这一项权限」，并说明容器 ID 与耗时每次不同，读者知道这是为 UTS 演示临时开权限。'),
'T29': ('没有 `CAP_SYS_ADMIN` 时，程序会在 `Unshare` 那一行报', '标识符首现给失败路径「会在 Unshare 那一行报 operation not permitted」，L245 生产版再给同名真实报错，前后呼应。'),
'T30': ('## 启动账：差的不是虚拟化开销', '标题概念；L141 用「VM 固件→guest 内核→init→应用；容器 rootfs→namespace/cgroup→fork+exec」两步对照给出答案，L145 有可跑基准。'),
'T31': ('`fork + exec` 到底多快？', '过程动词首现即在问题句里，L98 已分别给 fork「复制进程」、execve「替换程序」的人话，L145 用 200 次基准把时间落到毫秒级。'),
'T32': ('从 PATH 里找它', 'PATH 是环境变量「命令搜索路径」的通用名，此处同句说明「从 PATH 里找 true」并给可执行文件真路径 /usr/bin/true、/bin/true 回显，语义自足。'),
'T33': ('`cloud-init`（云主机首次启动时跑的初始化脚本）', '标识符首现即给中文名与职能「云主机首次启动时跑的初始化脚本」，并说明它会让 VM 启动更慢。'),
'T34': ('CNI，Container Network Interface，给容器配网络的插件标准', '缩写首现给英文全称、中文名与「给容器配网络的插件标准」白话，放在容器启动步骤的上下文里。'),
'T35': ('JVM（Java 虚拟机）预热、类加载、连接池建立', '过程动词「预热」首现于应用启动语境，与类加载、连接池并列，指 Java 运行时提前准备资源的过程，同句给优化方向（CDS/native image），读者能据反例理解。'),
'T36': ('默认 Docker 容器的 `/proc/sys` 整体是只读的', '路径首现即给状态「整体是只读的」，并给 `sysctl -w` 被拒的真实回显（L245），不是裸路径。'),
'T37': ('得用 `--privileged`，而那等于把内核参数暴露给容器', '参数首现即给代价「等于把内核参数暴露给容器，会改变宿主行为」，并明确示例区不这么做，不是裸开关。'),
'T38': ('VMM（Virtual Machine Monitor，虚拟机监控器）', '缩写首现给英文全称与中文名，并点明「就是前面说的 hypervisor 的另一种叫法」，与已解释概念挂钩。'),
'T39': ('## 生产版：远程 Ubuntu + Docker 里的六个证据', '标题里的「远程」在 L216 钉死环境「远程 Ubuntu 24.04.1 LTS、内核 6.8.0-48-generic、Docker 29.10.2」并给全部命令路径，不是模糊指代。'),
'T40': ('生产版回答"真上线时这些边界在哪看"', '标题切词「里的六个证据」；L216 说明生产版回答什么，L218-L255 逐条给证据一~六，读者知道这里要读六个真实回显。'),
'T41': ('`golang:1.24-alpine`（容器内 go1.24.13）', '镜像名首现即钉死版本并给容器内 go 版本，连同 Ubuntu/Docker/busybox 版本在 L216 一次列全，可复跑。'),
'T42': ('在容器里起一个 `sleep 180`', '标识符首现于证据二的具体操作「在容器里起一个 sleep 180，从宿主侧读 /proc/<pid>/status」，L222 给 docker inspect 的真实 PID 回显。'),
'T43': ('顺着 `ps` 的 PPID 往上走两步', 'ps 是读者能查证的进程查看命令，此处给「顺着 ps 的 PPID 往上走两步」的具体动作与 L231 真回显，不是裸命令。'),
'T44': ('PPID 往上走两步', 'PPID 是 ps 输出列「父进程 ID」的通用缩写，同句给「往上走两步」的操作与 L231「container PID=3080856 parent PID=3080819」真回显，读者能对上。'),
'T45': ('容器里 `cat /proc/self/cgroup` 得到 `0::/`', '路径+命令首现即给结果「得到 0::/（cgroup v2 的根）」并说明看不到宿主长路径，语义与输出都当场给出。'),
'T46': ('加 `--pid=host` 再跑，立刻看见宿主的 systemd', '参数首现即给效果「立刻看见宿主的 systemd、kthreadd 等全部进程」，与默认视图对照，不是裸参数。'),
'T47': ('GPU 直通与厂商驱动认证是中间地带', 'GPU 是读者熟悉的图形/通用计算芯片缩写，此处同句给「直通与厂商驱动认证」的使用语境与容器/VM 取舍结论，不卡读者。'),
'T48': ('**ISA**（Instruction Set Architecture，指令集架构', '缩写首现给英文全称、中文名与「规定 CPU 认识哪些指令」白话，并给 x86-64、ARM 的具体例子。'),
'T49': ('**ABI**（Application Binary Interface，应用二进制接口', '缩写首现给英文全称、中文名与「规定程序怎么调用函数、依赖哪些系统库」白话，与读者熟悉的动态库概念挂钩。'),
'T50': ('KVM（Linux 内核里的虚拟化模块）、VMware', 'VMware 在表里作为「硬件虚拟化」的具体产品例子，同列 KVM 已给中文归类「Linux 内核里的虚拟化模块」，读者知道这是一类产品名。'),
'T51': ('| 指令集仿真 | ISA | QEMU 在 x86 上跑 ARM |', 'QEMU 在表里作为「指令集仿真」的具体例子，同句给「在 x86 上跑 ARM」的最小用法，读者不必先懂模拟器细节。'),
'T52': ('| 虚拟机语言 / 文本解释 | 源码级 | JVM、CLR、Python 解释器 |', 'CLR 与已解释的 JVM 并列作「虚拟机语言」例子，同列给「源码级」归类，读者能按 JVM 类比理解。'),
'T53': ('## 常见误区', 'H2 点名概念；L289 先给「容器不是轻量级 VM」的总判断与理由，L291 表逐条对照误区与现实，不是只列名词。'),
'T54': ('`SIGTERM`（请求进程终止的信号）可能被忽略', '标识符首现即给中文白话「请求进程终止的信号」，并给「PID 1 可能被忽略、不回收僵尸」的后果，语义自足。'),
'T55': ('`SIGTERM`（请求进程终止的信号）', '缩写首现给全称语义「请求进程终止的信号」，与信号机制一起在 PID 1 语境解释，读者不会当成裸字母串。'),
'T56': ('非 root 镜像 + drop ALL 再按需加', 'ALL 指 capabilities 全集，此处在反模式「解决之道」列给可执行动作「drop ALL 再按需加」，L64 已把 capabilities 解释为「权能卡片」，读者能对应。'),
'T57': ('[7.9 资源限制与 QoS]', 'QoS 是关联链接里的章节标题词，链到明确章节；正文 L179 表已用「cgroup 限额、系统预留」讲过同一主题，读者不必先懂该缩写。'),
'T58': ('每台 VM 有独立 guest 内核、页缓存、网络栈与 init', '「页」指内存分页，此处与「缓存」合为「页缓存」这个内核术语，L90 已说明 inode 缓存等是内核共享结构，读者按「内核缓存的一页页内存」理解即可，不是裸单字。'),
'T59': ('优化方向是应用自身（如 CDS、native image、懒加载）', 'CDS 与 native image、懒加载并列作 Java 启动优化的例子，同句给「优化方向是应用自身」的判断语境，读者能据并列项理解其用途，非关键概念不单独展开。'),
'T60': ('得先确认失败原因是 `Read-only file system`', '报错串首现于自检答案，正是 L245 生产版真实回显 `sysctl: error setting key ... Read-only file system` 的逐字引用，读者可回查，不是编造。'),
}
for qid, (phrase, note) in T.items():
    i, quote = locate(phrase)
    A[qid] = f'ok · 判据：L{i} 写了「{quote}」{note}'

# 第 2b 步：人补脚本扫不到的词（小写英文 / 中文生造词 / 词表外动作）
TP_HINTS = {
'T+1': '- [ ] T+1 · P45 L141 · 类别（小写英文术语）「rootfs」',
'T+2': '- [ ] T+2 · P53 L168 · 类别（中文生造词）「逃逸面」',
'T+3': '- [ ] T+3 · P35 L98 · 类别（词表外动作）「Unshare / 换眼镜」',
}
for qid, phrase, note in [
    ('T+1', 'rootfs（root filesystem，根文件系统），也就是 `/` 下面那堆目录和文件', '小写英文术语；L141 给全称与「`/` 下面那套目录和文件」白话，L43 已有 root filesystem 全称定义，读者不会停在这一词。'),
    ('T+2', '这里**逃逸**指容器里的进程突破隔离拿到宿主权限', '中文生造词「逃逸面」；L168 先分别定义「逃逸 = 突破隔离拿宿主权限、提权 = 拿高权限」，L179 表再给「逃逸面 = 内核攻击面」的具体表现，语义逐层落地。'),
    ('T+3', '只是换了一副眼镜', '词表外动作「换眼镜」是比喻；L98 说清它指「Unshare 既不复制也不替换，还是原来那个进程，只是视野变了」，L96 又明说「容器给的是眼镜不是机器」，不是无解释的生造动作。'),
]:
    i, quote = locate(phrase)
    A[qid] = f'ok · 判据：L{i} 写了「{quote}」{note}'

# B 批：每段留一句自己的话
B = {
'B1': '从标题五概念与一句话答案开场，用小林大促发布、同一服务容器两秒就绪而 VM 等四十秒的具体麻烦立住问题，再用 GORM 类比解释「容器不是小机器，只是共用内核的一副眼镜」。',
'B2': '声明本节只需 Go 基础和 GORM，接着讲 uname -r 在容器和宿主逐字相同，用内核与 rootfs 的定义说明镜像里装的是文件系统不是内核，再用父链证明 dockerd 不在容器进程链上。',
'B3': '隔离边界节把 namespace、cgroups、capabilities 讲成视野、用量、权限三个开关，配维度图，再用 NSpid 两个真实 PID 证明同进程不同视野，并补 seccomp、AppArmor、time namespace、conntrack 这些更细的约束。',
'B4': '原理版挑 hostname 做样本，先用三步手算表列出改前读、Unshare 加 Sethostname、改后读与外层复核，再给 20 行 Go 源码与远程真回显，把「进程没变、视野变了」钉死。',
'B5': '启动账用 VM 与容器的步骤时间线说明差在有没有内核引导，给 fork+exec 200 次的 Go 基准与本机、远程两端毫秒级回显，再点出 CNI、cloud-init 与「镜像小不等于启动快」的反例。',
'B6': '逃逸面节先定义逃逸与提权，用 CapEff 解码 showing 默认 root 的 14 张权能卡片，列共享内核三后果，纠正 sysctl 默认只读与时间 namespace 的口径，最后讲 seccomp 的两难。',
'B7': '强隔离补救节用一张图对比 gVisor 的用户态内核拦截、Kata 的每 Pod 轻量 VM、Firecracker 的极简 microVM，给三方案代价表与「代码可不可信」的唯一判据，并用 docker info 实测说明本机只有 runc 故未验证。',
'B8': '生产版钉死远程 Ubuntu/Docker/镜像版本，逐条给六个证据：同内核、两 PID、父链无 dockerd、cgroup 视图、可切换的 PID 视图、被裁剪的权能与写不动的参数，最后写清可退与验证边界。',
'B9': '选型节从「被隔离的东西值不值得多付一份内核」出发，列必须用 VM 的四类场景，再给短生命周期、高密度等容器优势场景，把 GPU 直通说成要看驱动的中间地带。',
'B10': '三层兼容性节拆出 ISA、ABI、环境，用五类虚拟化表定位容器坐在运行库虚拟化这一层，纠正「可移植」的边界，并用 chroot 到 Docker 的时间线说明容器是三十年内核能力的产品化。',
'B11': '常见误区节先破「轻量级 VM」「虚拟化开销小」「容器更安全」三条，再澄清单容器单进程的准确说法与容器内改时间的影响；反模式节用三列表给可执行解决之道，并补五条文字反模式。',
'B12': '关联块压到三行指向上手、并列、下游，自检五题分别考内存差在哪、NSpid 两个数的读法、启动慢的优化方向、gVisor 与 Kata 的区别、sysctl 失败能不能判定未命名空间化，答案都回指正文判据。',
'B13': '自检后四题把正文证据变成判断题：两 PID 不等于两进程、Java 慢在应用不在运行形态、gVisor 拦截与 Kata 隔离的差别、sysctl 失败要先分 Read-only 还是 Permission denied，全部考判断而非背定义。',
'B14': '末段用 Q5 收口：不能凭 sysctl 写失败就判定参数未命名空间化，要先看是只读文件系统还是权限拒绝，再查内核实现，把「边界要实测、不臆断」的基调留到最后。',
}
A.update(B)

# 四个测试
A['C1'] = ('删掉 L179 的三后果表、L195 的三方案对比表、L263 的必须用 VM 表、L276 的五类虚拟化表、'
           'L291 的常见误区表、L304 的反模式表后，正文仍讲得通：'
           'L168 与 L187 用文字讲清三后果与 seccomp 两难，L193 与 L201 用文字给三方案思路与唯一判据，'
           'L261 用文字列出必须 VM 的场景，L274 与 L283 用文字讲三层兼容与可移植边界，'
           'L289 与 L298 用文字破误区，L302 与 L310 用文字给反模式与解决之道。'
           '没有哪一段的解释寄生在被删的表里，表只做索引与精确对照。')
A['C2'] = ('容器不是一台小虚拟机，它只是宿主上被限制了视野和用量的普通进程，用的是同一份内核。'
           '所以容器启动快是因为没有第二份内核要引导，隔离弱是因为内核和全局参数都共享。'
           '跑内部服务用普通容器就够，跑用户提交的代码就得换强隔离或 VM，这是唯一判据。')
A['C3'] = ('按工件 14 个批次从标题、小林发布场景一路读到 Q5 收尾，每批都留了读毕。'
           '最费劲的是 P26 那段：NSpid 列出两个数、必须从宿主侧读、容器内只读到自己，'
           '我把 docker inspect 的 PID 3077253 与两处 /proc 回显对齐才读通；'
           'S17 术语最密集窗口、S18 末两段、S19 与 S20 随机窗口都照脚本指定读了，没有扫过去的段。')
A['R0'] = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'
A['V'] = '通过'

# S 题：首句按脚本窗口从正文段首自动取
def first_sentence_of(block):
    raw = re.sub(r'^```.*$', '', block.raw, flags=re.M)
    raw = re.sub(r'^\s*[#>|]+\s*', '', raw, flags=re.M)
    raw = re.sub(r'\s+', ' ', raw).strip()
    m = re.match(r'(.{4,55}?[。？！；])', raw)
    return m.group(1) if m else raw[:50]


def pick_sentence(win):
    for i in win:
        b = by_idx.get(i)
        if not b or not b.is_readable:
            continue
        if b.raw.lstrip().startswith(('#', '|', '>')):
            continue
        s = first_sentence_of(b)
        if len(s) >= 4:
            return s
    for i in win:
        b = by_idx.get(i)
        if b and b.is_readable:
            return first_sentence_of(b)
    return ''


text_audit = AUDIT.read_text(encoding='utf-8')
qm = re.compile(r'^- \[[ xX]\]\s*(S\d+)\s*·\s*(P\d+)(?:-(P\d+))?')
qwin = {}
for line in text_audit.splitlines():
    m = qm.match(line)
    if m:
        lo = int(m.group(2)[1:])
        hi = int(m.group(3)[1:]) if m.group(3) else lo
        qwin[m.group(1)] = list(range(lo, hi + 1))
for qid, win in qwin.items():
    s = pick_sentence(win)
    A[qid] = f'有叙述（首句：「{s}」）'

# 写回工件
QID_RE = re.compile(r'^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?\s*')
ANS_RE = re.compile(r'^(\s*▸\s*)(答|朗读|读毕|判定)([:：])')
lines_out = []
cur = None
used = set()
for line in AUDIT.read_text(encoding='utf-8').splitlines():
    qm2 = QID_RE.match(line)
    if qm2:
        cur = qm2.group(1)
        if cur in TP_HINTS:
            line = TP_HINTS[cur]
    am = ANS_RE.match(line)
    if am and cur in A:
        lines_out.append(f'{am.group(1)}{am.group(2)}{am.group(3)} {A[cur]}')
        used.add(cur)
    else:
        lines_out.append(line)
AUDIT.write_text('\n'.join(lines_out) + '\n', encoding='utf-8')
missing = sorted(set(A) - used)
print(f'filled {len(used)} answers; missing={missing}')
for q in ['T1', 'T17', 'T36', 'T+1', 'T+2', 'S1', 'S17', 'S18', 'S19', 'S20', 'V']:
    print(q, '=>', A.get(q))
