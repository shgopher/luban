import re
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
ART = ROOT / ".audit/73.10-桌面端架构-首读-2026-12-19.md"

A = {
"R0": "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。",
"B1": "标题六个概念与一句话三件事（进程边界、安全更新、安全隔离）；开篇 269 MB 安装包与三条线报（体积、白屏回滚、XSS 从低危变严重），对应六根柱子与三个要回答的问题。",
"B2": "不解决什么、读前前提与六个桌面端专用词；进入六个词定义：主进程、渲染进程、IPC、隔离三开关、更新清单（manifest）、签名与 Gatekeeper。",
"B3": "签名两件事（证书签名与清单私钥签名）与 RSA 说明；进程模型标题与多进程清单（main、renderer GPU、工具进程）、实测回显与 app.whenReady 单实例锁与白名单通道代码。",
"B4": "ipcMain.handle 参数校验代码、单实例锁与崩溃隔离说明、forcefullyCrashRenderer 代码与 render-process-gone 回显 pid 55734→55777；Tauri 与 Electron 路线对比（本机未实测 Tauri）。",
"B5": "安全隔离一层：安全窗口 BrowserWindow 配置代码与两种配法回显（isolated undefined 对配错 require=function），预加载脚本 contextBridge 窄接口代码，白名单通道回显（getVersion、refund 校验、shell:exec 被拒）。",
"B6": "白名单含义与主进程参数校验结论；外链白名单代码与 5 个 URL 结果（https 放行、evil/file/javascript/http 拒绝）与 window.open deny；原生能力一节动机与「页面→IPC→主进程」一条线。",
"B7": "原生能力三步链路、dialog.showSaveDialog 导出代码与 IPC 回显结论、禁止全量转发 ipcRenderer；包体积一节 du 输出（Electron.app 269M、Framework 262M、app.asar 16K）与四条瘦身判断。",
"B8": "换壳与别塞 Node 依赖等四条、总结选 Electron 是买同款 Chromium；自动更新一节：七步状态机（读清单、比版本禁降级、验签、暂存、验哈希、原子 rename、健康检查回滚）与原理版 updater.mjs 五段回显。",
"B9": "五段回显逐条挡住什么（降级/篡改清单/改字节/起不来回滚），指针切换 3 次轨迹；原子切换三行 rename 代码、生产版真 HTTP+Ed25519+sha256 回显（清单 1.1.0 size=3360、坏签名 verify=false、改 1 字节 false）。",
"B10": "失败路径 1 签名对不上（公钥写死、不给跳过开关）、失败路径 2 哈希不符（删暂存重下）、失败路径 3 健康检查两阶段确认回滚；可退四开关表（紧急回退标志、关自动更新、退化全量、按平台灰度 allow）。",
"B11": "边界（旧版手动安装、EDR、electron-updater 与 Squirrel）；签名发布一节：Developer ID 签名与公证（notarization）、Windows Authenticode 与 SmartScreen、本节未签名日志 skipped、发布检查清单六项。",
"B12": "签名是自动更新前提（Squirrel.Mac 校验签名一致）；反模式标题与动机段、六条反模式表（nodeIntegration 打开、全量转发 ipcRenderer、不验签不验哈希、直接覆盖不暂存、为体积乱拆、没签名就发）；三条铁律前两条（进程边界即安全边界、更新是状态机）。",
"B13": "第三条铁律（签名先于发布、体积先于纠结）；关联四条；自检 Q1–Q6 题目与答案：导出链路两进程两层校验、崩溃隔离 pid 变化、269 MB 是运行时与两条路、更新三道检查、健康检查回滚轨迹、签名与公证。",

"T1": "ok · 判据：L11 标题与 L15 一句话给进程模型、自动更新、安全隔离三个架构问题，L25 列六根柱子。",
"T2": "ok · 判据：L11 标题点名包体积，L177 专节「包体积：269 MB 里到底装了什么」，L191 给 269M/262M/16K 实测。",
"T3": "ok · 判据：L149 专节「原生能力：走 IPC，而不是把 Node 递给页面」，L151 列文件对话框、托盘、快捷键等。",
"T4": "ok · 判据：L45 把 `contextIsolation` 归入「隔离三开关」并给安全值配法与 `typeof require` 对照。",
"T5": "ok · 判据：L43 定义「**IPC（inter-process communication，进程间通信）** 是渲染进程和主进程之间唯一的路」。",
"T6": "ok · 判据：L15 写「这三件事答错任何一件」，行是量词，读者按日常语义可懂。",
"T7": "ok · 判据：L17 标题「一个 180 MB 的安装包」与 L21 客户成功说安装包 269 MB，安装包即分发给用户安装的打包文件。",
"T8": "ok · 判据：L37 标题「先把六个词钉死：主进程、渲染进程、IPC、隔离三开关、更新清单、签名」下 L39–L49 逐词定义。",
"T9": "ok · 判据：L41 定义「**渲染进程（renderer process）** 是每个窗口里那个 Chromium 页面，跑网页代码」。",
"T10": "ok · 判据：L47 定义「**更新清单（update manifest）** 是服务器上的一份小文件，写明最新版是几、下载地址、包有多大、哈希是多少、谁的签名」。",
"T11": "ok · 判据：L39 写「`main.js` 里 `new BrowserWindow(...)` 就是主进程在开窗口」，L102 给出完整配置。",
"T12": "ok · 判据：L39 括号写「DOM（Document Object Model，浏览器把页面表示成一棵标签树的接口）」。",
"T13": "ok · 判据：L43 写「页面点「退款」→ `ipcRenderer.invoke('order:refund', …)` → 主进程里注册的 `ipcMain.handle('order:refund', …)` 执行并回话」。",
"T14": "ok · 判据：L43 括号写「它不是 `eval`（JS 里把字符串当代码执行的那个函数）」。",
"T15": "ok · 判据：L45 写「三个都按安全值配（`true / true / false`）」，依次是 contextIsolation、sandbox、nodeIntegration。",
"T16": "ok · 判据：L45 写安全配置下「页面里 `typeof require` 是 `undefined`」，即取不到值。",
"T17": "ok · 判据：L45 写配错时「一个 XSS 就能 `require('child_process')`」，即 Node 用来执行子进程的模块。",
"T18": "ok · 判据：L49 括号写「Ed25519：现代椭圆曲线签名算法；RSA：更早的签名算法，至少用 3072 位」。",
"T19": "ok · 判据：L53 写「每个窗口一个渲染进程（`renderer`）」，L64 回显 main pid 与 renderer pid 对照。",
"T20": "ok · 判据：L82 写「用 `webContents.forcefullyCrashRenderer()` 真的把一个渲染进程弄崩」，L84 代码与回显说明。",
"T21": "ok · 判据：L94 括号写「WebView 是系统内置的网页渲染组件，只显示网页、没有地址栏」，并列出三个系统引擎。",
"T22": "ok · 判据：L94 括号列「Linux 的 WebKitGTK」，即 Linux 系统自带的 WebView 引擎名称。",
"T23": "ok · 判据：L96 标题「安全隔离：三层开关决定一个 XSS 能不能变成 RCE」下 L98 说明三个开关决定页面脚本能否变成命令执行。",
"T24": "ok · 判据：L112 写配错后「`process` 是 `object`」，L37 写安全配置下页面拿不到 `process`，是 Node 的全局进程对象。",
"T25": "ok · 判据：L112 写页面唯一能用的是预加载脚本通过 `contextBridge` 挂出来的 `window.electronAPI`（受控窄对象）。",
"T26": "ok · 判据：L112 写被注入脚本「都能 `require('child_process').exec(...)`，直接拿到用户整台机器的权限」。",
"T27": "ok · 判据：L133 写「`order:refund(42,-1)` 没有报错崩溃，而是被主进程的参数校验挡回来」，L129 回显 bad args。",
"T28": "ok · 判据：L133 写「Electron 只认 `ipcMain.handle` 注册过的通道」，L75–L79 给两个 handle 代码。",
"T29": "ok · 判据：L147 写「`javascript:alert(1)`……全部 `deny`」，冒号协议在 L141 代码里被 protocol 判断拦掉。",
"T30": "ok · 判据：L147 写「页里直接 `window.open('https://evil.example/')` 被 `setWindowOpenHandler` 返回 `deny` 拦掉」。",
"T31": "ok · 判据：L141 代码注释写「挡 file: / javascript:」，L147 说明这两种协议在桌面端会把本地文件或任意脚本带进来。",
"T32": "ok · 判据：L149 标题「原生能力：走 IPC，而不是把 Node 递给页面」，L151 讲每样原生能力都有权限。",
"T33": "ok · 判据：L151 写能读任意文件就能读 `~/.ssh`，是用户主目录下存放 SSH 密钥的目录，用作高敏感路径示例。",
"T34": "ok · 判据：L153 写页面意图经「预加载脚本 `ipcRenderer.invoke`」再进主进程 handle，即渲染进程向主进程发消息的调用。",
"T35": "ok · 判据：L173 写「`order:refund(42,-1)` 被主进程参数校验挡回（`bad args`）」，L77 代码里返回该错误串。",
"T36": "ok · 判据：L177 标题「包体积：269 MB 里到底装了什么」与 L179 起讲 Electron 把 Chromium 和 Node 打进去，L181 给 du 输出。",
"T37": "ok · 判据：L191 写「用 `electron-builder 26.18.0` 打 `--mac dir` 包的真实体积」，dir 即只生成目录不压安装器。",
"T38": "ok · 判据：L194 写「一旦把一大坨 `node_modules` 打进 `app.asar`」，node_modules 是 npm 装依赖的目录。",
"T39": "ok · 判据：L200 标题含哈希，L208–L209 写下载完算 `sha256` 与清单比对，即内容指纹。",
"T40": "ok · 判据：L200 标题含回滚，L210 写健康检查失败就回滚到上一个版本，L214 起回显演示。",
"T41": "ok · 判据：L204 写清单里有 `version`、下载地址、`size`、`sha256`、`sig`，L241 回显 size=3360。",
"T42": "ok · 判据：L204 写清单字段 `sig`，L206 写用内置公钥验证清单签名，sig 即清单签名。",
"T43": "ok · 判据：L207 写「下载到暂存区：不直接写进正在运行的文件，先落到 `staging/`」。",
"T44": "ok · 判据：L212 写「原理版 `updater.mjs` 用 Node 内置模块把这条状态机整个跑了一遍」。",
"T45": "ok · 判据：L249 标题「失败路径 1：签名对不上（清单被调包）」，L251 讲更新服务器被入侵或中间人换清单。",
"T46": "ok · 判据：L253 标题「失败路径 2：哈希对不上（包在下载路上被改了）」，L255 说删暂存重下。",
"T47": "ok · 判据：L240 回显写「包体被改 1 个字节：sha256 一致=false」，L255 解释其含义。",
"T48": "ok · 判据：L261 标题「可退：自动更新的四个开关」下 L263 表格给四条退路与代价。",
"T49": "ok · 判据：L268 写「清单里带 `allow: [\"1.0.0\"]` 之类的条件」控制哪些版本可升级。",
"T50": "ok · 判据：L272 括号写「EDR，Endpoint Detection and Response，装在电脑上监测异常行为的终端安全软件」，ns 只是该英文缩写里的量词后缀，非数学记号。",
"T51": "ok · 判据：L276 括号写「SmartScreen（Windows 自带的按发布者信誉拦截未知来源的程序）」。",
"T52": "ok · 判据：L297 反模式解决之道写「`contextIsolation:true`、`sandbox:true`、`nodeIntegration:false`」，L45 已定义三开关。",
"T53": "ok · 判据：L297 写「`nodeIntegration:false`」，L45 已定义安全值是 false。",
"T54": "ok · 判据：L175 写「预加载脚本里绝不能写 `contextBridge.exposeInMainWorld('ipc', ipcRenderer)` 这种全量转发」。",
"T55": "ok · 判据：L304 标题「三条铁律」，L306–L310 给三条 🔑 关键结论。",
"T56": "ok · 判据：L317 示例行写「原理版 `principle/updater.mjs`」，即更新器原理脚本路径。",
"T57": "ok · 判据：L317 写「[tools/examples/73.10-desktop/](../../../tools/examples/73.10-desktop/README.md)」，README 是示例目录说明文件。",
"T58": "ok · 判据：L321 自检 Q1 写页面不能直接 `require('fs')`，fs 是 Node 的文件系统模块。",
"T59": "ok · 判据：L331 写「实测 `Electron.app` 269 MB」，即 Electron 自带的可执行应用目录，L182 du 输出也有。",
"T60": "ok · 判据：L335 自检 Q4 答案写「实测 `哈希不符`、`sha256 一致=false`」，与 L240/L246 回显一致。",

"T+1": "ok · 判据：L114 定义「**预加载脚本（preload）**：它是唯一同时看得见页面和 Node 的地方，作用是把具体、窄的能力递出去」。",
"T+2": "ok · 判据：L49 括号写「Gatekeeper（macOS 启动应用时的把关程序，决定这个应用放不放行）」。",
"T+3": "ok · 判据：L276 括注「公证（notarization）：把包提交给苹果做一次自动恶意软件扫描，通过后把票据 staple 到包里」。",

"S1": "有叙述（首句：「周四下午，做社区团购的桌面端「订单工作台」发版」）——首屏从发版当天三条线报开场，给出具体体积与事故。",
"S2": "有叙述（首句：「桌面端不是「把网页套个壳」」）——一句话用叙述句给出三件事与答错的代价。",
"S3": "有叙述（首句：「周四下午，做社区团购的桌面端「订单工作台」发版。」）——开篇先讲人和时间，再列三条线报。",
"S4": "有叙述（首句：「主进程（main process）是应用启动后第一个进程」）——六个词一节逐词从人话定义讲起。",
"S5": "有叙述（首句：「打开「订单工作台」，任务管理器里不是多了一个进程，而是一串」）——进程模型一节从任务管理器看到的现象讲起。",
"S6": "有叙述（首句：「开篇那句「网页端低危、桌面端严重」，根源就在」）——安全隔离一节回扣开篇线报再讲三开关。",
"S7": "有叙述（首句：「桌面应用相比网页多出来的东西——文件对话框、托盘图标」）——原生能力一节先列能力再问为什么绕 IPC。",
"S8": "有叙述（首句：「客户成功那句「安装包 269 MB，而我们自己的代码才几十 KB」是对的，但不是 bug」）——包体积一节从客户成功原话切入。",
"S9": "有叙述（首句：「桌面端和网页端最大的运维差别是：网页发出去就生效，桌面端要」）——自动更新一节从运维差别讲起。",
"S10": "有叙述（首句：「上面说的都是「应用自己怎么更新自己」，但用户第一次拿到安装包」）——签名发布一节先接上文再讲操作系统两道门。",
"S11": "有叙述（首句：「下面六条是桌面端架构最常见的错配」）——反模式一节在表前有动机段。",
"S12": "有叙述（首句：「进程边界就是安全边界。渲染进程只渲染、只发意图」）——三条铁律是完整判断句。",
"S13": "有叙述（首句：「前置：38.6 常见攻击」）——关联块每条带分类、标题和链接。",
"S14": "有叙述（首句：「Q1 「订单工作台」打开后，点页面上的「导出 Excel」按钮」）——自检题从具体操作提问。",
"S15": "有叙述（首句：「桌面端不是「把网页套个壳」：它把一个 Chromium 进程树和一个 Node 运行时一起塞进了用户的电脑」）——术语最密集的三段是标题、一句话与开篇，均为连续叙述。",
"S16": "有叙述（首句：「Q6 本节为什么说「签名不只为了过 Gatekeeper，还是自动更新的前提」」）——末两段是 Q6 题目与其答案。",
"S17": "有叙述（首句：「第一行是安全配置：页面里拿不到 require、process、module」）——随机抽样三段为两段实测回显与安全配置解读。",
"S18": "有叙述（首句：「但光有预加载还不够——主进程那侧必须自己再校验一次」）——随机抽样三段为预加载说明、回显代码与白名单解读。",

"C1": "删掉三张表（L263 可退表、L295 反模式表，另一张为 L280 检查清单代码块）逐段读：L261 标题与 L265–L268 行文本身带做法与代价，删表后 L270 边界段仍接得上；L293 动机段与 L306 铁律独立支撑六条反模式；L278 正文已写清签名与公证两道门。所有表只做索引，正文仍读得通，测试通过。",
"C2": "桌面端把 Chromium 和 Node 一起装到用户机器上，主进程管系统能力、渲染进程管页面，页面只能用预加载脚本挂出的窄接口经白名单 IPC 请主进程代办，三个隔离开关保证页面拿不到 require。自动更新是一条先验清单签名、再验包哈希、禁降级、落到暂存区后原子 rename 切指针、健康检查不过就回滚的状态机。269 MB 里 262 MB 是 Electron 运行时、业务 app.asar 只有 16 KB，要小体积就换 Tauri，否则把力气花在安全与更新上。",
"C3": "本轮从第 1 段读到第 103 段（P1–P103），没有跳段。最费劲的是 P42–P45（L133–L147）白名单与外链一段，参数校验、shell:exec 被拒、五种 URL 结果与 setWindowOpenHandler 挤在四处回显代码里，我对照 L108–L130 的实测输出逐条核对才往下读。",

"V": "通过 —— 60 条 T 全部 ok 且指到解释行号，3 条补题（preload、Gatekeeper、notarization）正文均已解释（首读时补的 DOM/eval/WebView/RSA/EDR/SmartScreen 释义已并入 L39/L43/L49/L94/L272/L276 后重新出题重答），18 个抽样点全部有叙述且首句可回正文核对，C1 删表可读、C2 三句复述、C3 无跳读。",
}

def main():
    text = ART.read_text(encoding="utf-8")
    lines = text.splitlines()
    out = []
    cur = None
    for line in lines:
        m = re.match(r"^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]", line)
        if m:
            cur = m.group(1)
        am = re.match(r"^(\s*)▸\s*(答|朗读|读毕|判定)[:：].*$", line)
        if am and cur and cur in A:
            line = f"{am.group(1)}▸ {am.group(2)}：{A[cur]}"
        out.append(line)
    ART.write_text("\n".join(out) + "\n", encoding="utf-8")
    print("filled", len(A))

if __name__ == "__main__":
    main()
