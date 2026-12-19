# 73.10-desktop：桌面端架构的示例

[73.10 桌面端架构](../../../v2/L4-组件与技术/73-前端与客户端架构/73.10-桌面端架构.md) 的配套代码。分两层：

- `principle/updater.mjs`：不依赖任何框架的 Node 脚本（只用 `node:crypto` / `node:fs`），演一遍桌面端自动更新的状态机：清单 → 比版本（禁降级）→ Ed25519 验签 → 下载到暂存 → sha256 验哈希 → 原子切换指针 → 健康检查失败回滚。
- `prod/app/`：一个真 Electron **45.8.2** 应用（`main.js` 主进程 + `preload.js` 预加载 + `index.html` / `renderer.js` 渲染进程），在 macOS 上真跑，逐条量：进程模型、`contextIsolation` / `sandbox` / `nodeIntegration`、IPC 白名单、外链白名单、渲染进程崩溃隔离、自动更新。

## 目录

| 路径 | 内容 |
|---|---|
| `package.json` | `devDependencies.electron=45.8.2`，`main=prod/app/main.js`（打包入口） |
| `electron-builder.yml` | 打包配置：`mac.target=dir`、`identity: null`（不签名，只为量体积） |
| `principle/updater.mjs` | 原理版更新状态机（Ed25519 密钥对现场生成、两版 payload、五种场景） |
| `prod/app/main.js` | 生产版主进程：单实例锁、白名单 IPC（`app:getVersion` / `order:refund`）、`openExternalSafe`、窗口创建与安全选项、`forcefullyCrashRenderer`、自动更新 |
| `prod/app/preload.js` | 预加载脚本：`contextBridge.exposeInMainWorld('electronAPI', …)`，只暴露三个窄接口 |
| `prod/app/index.html`、`prod/app/renderer.js` | 渲染进程页面：没有 Node 能力，只调 `window.electronAPI` |
| `run.sh` | 一键复跑：写 `raw/00-env.txt`、`raw/01-principle.txt`、`raw/02-electron.txt` |
| `raw/00-env.txt` | 运行环境与体积（node v22.23.2 / Darwin 24.6.0 arm64 / electron 45.8.2） |
| `raw/01-principle.txt` | 原理版真实回显 |
| `raw/02-electron.txt` | Electron 应用真实回显（A–F 六组） |
| `raw/03-package.txt` | electron-builder 26.18.0 打包 `--mac dir` 的体积实测（打包后已删 `prod/dist`，按下面命令可重建） |

## 跑法

```bash
cd tools/examples/73.10-desktop
./run.sh                      # 首次会自动 npm i electron@45.8.2 并下载 Electron 运行时（约 269 MB）
node principle/updater.mjs    # 只跑原理版

# 可选：打包量体积（会生成 269 MB 的 prod/dist，量完可删）
CSC_IDENTITY_AUTO_DISCOVERY=false npx electron-builder --mac dir
du -sh prod/dist/mac-arm64/LubanDesktopDemo.app
```

## 实测结论（2026-12-19，本机 macOS Darwin 24.6.0 arm64 / Node v22.23.2）

原理版（`raw/01-principle.txt`）：

- 正常升级 1.0.0 → 1.1.0：`applied=true reason=ok current=1.1.0 包体=442 B sha256=8c95200bc523…`
- 拿 1.0.9 试图「降级/重装」：`applied=false reason=版本不更新（1.0.9 <= 1.1.0），拒绝降级/重装`
- 清单签名被改成假值：`applied=false reason=manifest 签名无效，拒绝`
- 包体被改 1 个字节：`applied=false reason=哈希不符（期望 8c95200b… 实得 49d407cb…），拒绝`
- 新版本起不来（没写出 `healthy` 标记）：`健康检查通过=false → 回滚后 current=1.1.0`，指针切换总次数 3（升级 2 次 + 回滚 1 次）

Electron 45.8.2 应用（`raw/02-electron.txt`，Chrome 156.0.8078.159 / Node 24.24.0）：

- 进程模型：`main pid=55660`，`renderer pid=55734`，不同进程；单实例锁 `true`。
- 安全隔离（`contextIsolation=true / sandbox=true / nodeIntegration=false`）：渲染进程里 `require`、`process`、`module` 全是 `undefined`，`window.electronAPI` 是 `object`，`getVersion()` 返回 `1.0.0`。
- 刻意配错（`nodeIntegration=true / contextIsolation=false`）：渲染进程里 `require` 是 `function`、`process` 是 `object`、能读到 `process.versions.electron=45.8.2`。
- IPC 白名单：`app:getVersion` → `1.0.0`；`order:refund(42,19900)` → `{"ok":true,…}`；`order:refund(42,-1)` → `{"ok":false,"error":"bad args"}`；未注册通道 `shell:exec` → `No handler registered for 'shell:exec'`。
- 外链白名单：`https://luban.example/help` allow；`https://evil.example/phish`、`file:///etc/passwd`、`javascript:alert(1)`、`http://luban.example/` 全部 deny；`window.open('https://evil.example/')` 被 `setWindowOpenHandler` 拒绝。
- 渲染进程崩溃：`render-process-gone reason=killed exitCode=2 main存活=true`；重载后新 renderer pid=55777，`window.electronAPI` 仍是 `object`。
- 自动更新：清单 `version=1.1.0 size=3360 sha256=2c61e539d83f…`；`1.0.0 -> 1.1.0：applied=true step=switched`，`current.json` 指向 1.1.0；同版本再检查被拒（`1.1.0 <= 1.1.0 拒绝降级`）；坏签名 `verify=false`；包体改 1 字节 `sha256 一致=false`。
- 体积（`raw/00-env.txt`、`raw/03-package.txt`）：`node_modules/electron/dist/Electron.app` 269 MB；`electron-builder --mac dir` 打出的 `LubanDesktopDemo.app` 也是 **269 MB**，其中 `app.asar` 只有 **16 KB**，`Electron Framework.framework` 占 262 MB；打包日志明确 `skipped macOS code signing`（`identity: null`，没证书所以没签）。