// 73.10 生产版：一个真 Electron 45.8.2 应用的 main 进程，把桌面端架构里的关键取舍逐条实测一遍。
// 跑法：在 tools/examples/73.10-desktop 下 ./run.sh（或 node_modules/.bin/electron prod/app）
const { app, BrowserWindow, ipcMain } = require('electron')
const path = require('node:path')
const fs = require('node:fs')
const os = require('node:os')
const http = require('node:http')
const crypto = require('node:crypto')

app.disableHardwareAcceleration()
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

// ---------------------------------------------------------------- 工具：等窗口加载完
const once = (emitter, ev) => new Promise((resolve) => emitter.once(ev, (...a) => resolve(a)))
async function load(win) {
  const p = once(win.webContents, 'did-finish-load')
  await win.loadFile(path.join(__dirname, 'index.html'))
  await p
}
function makeWindow(webPreferences) {
  return new BrowserWindow({ show: false, width: 480, height: 320, webPreferences })
}
const ask = (win, expr) => win.webContents.executeJavaScript(expr)

// ---------------------------------------------------------------- 外链白名单（主进程里唯一的开门人）
const ALLOWED_ORIGINS = new Set(['https://luban.example'])
function openExternalSafe(raw) {
  let u
  try { u = new URL(raw) } catch { return { allowed: false, reason: '不是合法 URL' } }
  if (u.protocol !== 'https:') return { allowed: false, reason: `协议 ${u.protocol} 不允许` }
  if (!ALLOWED_ORIGINS.has(u.origin)) return { allowed: false, reason: `来源 ${u.origin} 不在白名单` }
  return { allowed: true, reason: 'ok' }
}

// ---------------------------------------------------------------- 自动更新：清单 + Ed25519 签名 + sha256
const { publicKey, privateKey } = crypto.generateKeyPairSync('ed25519')
const sha256 = (buf) => crypto.createHash('sha256').update(buf).digest('hex')
const parseV = (v) => v.split('.').map(Number)
const cmpV = (a, b) => { const x = parseV(a), y = parseV(b); return x[0] - y[0] || x[1] - y[1] || x[2] - y[2] }
const signManifest = (version, payload) => {
  const digest = sha256(payload)
  return { version, size: payload.length, sha256: digest, sig: crypto.sign(null, Buffer.from(`${version}|${digest}`), privateKey).toString('hex') }
}

function startManifestServer(payloads) {
  const server = http.createServer((req, res) => {
    if (req.url === '/latest.json') { res.writeHead(200, { 'content-type': 'application/json' }); return res.end(JSON.stringify(payloads.latest)) }
    if (req.url === '/tampered.json') { res.writeHead(200, { 'content-type': 'application/json' }); return res.end(JSON.stringify(payloads.tampered)) }
    if (req.url === '/payload.bin') { res.writeHead(200); return res.end(payloads.payload) }
    if (req.url === '/payload-tampered.bin') { const b = Buffer.from(payloads.payload); b[0] ^= 0xff; res.writeHead(200); return res.end(b) }
    res.writeHead(404); res.end()
  })
  return new Promise((resolve) => server.listen(0, '127.0.0.1', () => resolve({ server, port: server.address().port })))
}

async function checkAndApplyUpdate({ baseUrl, currentVersion, dataDir }) {
  const manifest = await (await fetch(`${baseUrl}/latest.json`)).json()
  if (cmpV(manifest.version, currentVersion) <= 0) return { applied: false, step: 'version', reason: `${manifest.version} <= ${currentVersion} 拒绝降级` }
  const sigOk = crypto.verify(null, Buffer.from(`${manifest.version}|${manifest.sha256}`), publicKey, Buffer.from(manifest.sig, 'hex'))
  if (!sigOk) return { applied: false, step: 'signature', reason: '清单签名无效' }
  const buf = Buffer.from(await (await fetch(manifest.url)).arrayBuffer())
  const got = sha256(buf)
  if (got !== manifest.sha256) return { applied: false, step: 'hash', reason: `哈希不符 期望 ${manifest.sha256.slice(0, 8)}… 实得 ${got.slice(0, 8)}…` }
  const staging = path.join(dataDir, 'staging', manifest.version)
  fs.mkdirSync(staging, { recursive: true })
  fs.writeFileSync(path.join(staging, 'payload.bin'), buf)
  const target = path.join(dataDir, 'versions', manifest.version)
  fs.mkdirSync(target, { recursive: true })
  fs.writeFileSync(path.join(target, 'payload.bin'), buf)
  // 原子切换：先写临时指针，再 rename 覆盖 current.json
  const pointer = path.join(dataDir, 'current.json')
  fs.writeFileSync(pointer + '.tmp', JSON.stringify({ version: manifest.version, dir: target, size: buf.length }))
  fs.renameSync(pointer + '.tmp', pointer)
  return { applied: true, step: 'switched', reason: 'ok', version: manifest.version }
}

// ---------------------------------------------------------------- 主流程
app.whenReady().then(async () => {
  const out = []
  const log = (...a) => { const line = a.join(' '); out.push(line); console.log(line) }
  const lock = app.requestSingleInstanceLock() // 单实例锁：第二次启动会被挡住，交给第一个实例
  log('== A. 进程模型 ==')
  log(`electron=${process.versions.electron} chrome=${process.versions.chrome} node=${process.versions.node}`)
  log(`main pid=${process.pid} 单实例锁=${lock}`)

  // 白名单通道：只有这两个 handle 存在；别的通道一调就是 "No handler registered"
  ipcMain.handle('app:getVersion', () => app.getVersion())
  ipcMain.handle('order:refund', (_e, { orderId, amount }) => {
    if (!Number.isInteger(orderId) || !Number.isInteger(amount) || amount <= 0 || amount > 1_000_000) return { ok: false, error: 'bad args' }
    return { ok: true, orderId, amount }
  })

  // ---- B. 安全隔离：同一个页面，两种 webPreferences
  const safeWin = makeWindow({ contextIsolation: true, sandbox: true, nodeIntegration: false, preload: path.join(__dirname, 'preload.js') })
  safeWin.webContents.setWindowOpenHandler(({ url }) => { log(`  window.open(${url}) → deny`); return { action: 'deny' } })
  safeWin.webContents.on('will-navigate', (e, url) => { e.preventDefault(); log(`  will-navigate(${url}) → 已拦截`) })
  await load(safeWin)
  const rpid = safeWin.webContents.getOSProcessId()
  log('== B. 安全隔离（contextIsolation=true / sandbox=true / nodeIntegration=false） ==')
  log(`renderer pid=${rpid}（与 main pid=${process.pid} 不同进程）`)
  const probeSafe = await ask(safeWin, `(async () => JSON.stringify({
    require: typeof require, process: typeof process, module: typeof module,
    api: typeof window.electronAPI, version: await window.electronAPI.getVersion() }))()`)
  log('isolated renderer 看到：' + probeSafe)

  const unsafeWin = makeWindow({ contextIsolation: false, sandbox: false, nodeIntegration: true, preload: path.join(__dirname, 'preload.js') })
  await load(unsafeWin)
  const probeUnsafe = await ask(unsafeWin, `JSON.stringify({ require: typeof require, process: typeof process, versions: process ? process.versions.electron : null })`)
  log('刻意配错的 renderer（nodeIntegration=true）看到：' + probeUnsafe)
  unsafeWin.destroy()

  // ---- C. IPC 白名单
  log('== C. IPC 白名单 ==')
  log('app:getVersion -> ' + (await ask(safeWin, 'window.electronAPI.getVersion()')))
  log('order:refund(42,19900) -> ' + JSON.stringify(await ask(safeWin, 'window.electronAPI.refund(42, 19900)')))
  log('order:refund(42,-1) -> ' + JSON.stringify(await ask(safeWin, 'window.electronAPI.refund(42, -1)')))
  try {
    await ask(safeWin, `window.electronAPI.debugInvoke('shell:exec', 'rm -rf /')`)
    log('shell:exec -> 未被拦截（不应该发生）')
  } catch (e) {
    log('shell:exec -> 被拒：' + String(e.message).split('\n')[0])
  }

  // ---- D. 外链白名单
  log('== D. 外链白名单 ==')
  for (const u of ['https://luban.example/help', 'https://evil.example/phish', 'file:///etc/passwd', 'javascript:alert(1)', 'http://luban.example/']) {
    const r = openExternalSafe(u)
    log(`${u} -> ${r.allowed ? 'allow' : 'deny'}（${r.reason}）`)
  }
  await ask(safeWin, `window.open('https://evil.example/')`).catch(() => {})

  // ---- E. 渲染进程崩溃不影响主进程
  log('== E. 渲染进程崩溃隔离 ==')
  const goneP = once(safeWin.webContents, 'render-process-gone')
  safeWin.webContents.forcefullyCrashRenderer()
  const [, details] = await goneP
  log(`render-process-gone reason=${details.reason} exitCode=${details.exitCode} main存活=${app.isReady() && !safeWin.isDestroyed()}`)
  const reloadP = once(safeWin.webContents, 'did-finish-load')
  safeWin.webContents.reload()
  await reloadP
  log(`重载后 renderer pid=${safeWin.webContents.getOSProcessId()} 页面可用=${(await ask(safeWin, 'typeof window.electronAPI'))}`)

  // ---- F. 自动更新
  log('== F. 自动更新（真 HTTP + Ed25519 + sha256 + 原子指针） ==')
  const dataDir = fs.mkdtempSync(path.join(os.tmpdir(), 'luban-desktop-'))
  const payload = Buffer.from('luban-desktop-app v1.1.0 build 2026-12-19\n'.repeat(80))
  const latest = signManifest('1.1.0', payload)   // { version, size, sha256, sig }
  const { server, port } = await startManifestServer({ latest, payload })
  latest.url = `http://127.0.0.1:${port}/payload.bin`  // url 不参与签名，端口确定了再填
  log(`清单 version=${latest.version} size=${latest.size} sha256=${latest.sha256.slice(0, 12)}… url=${latest.url}`)

  const u1 = await checkAndApplyUpdate({ baseUrl: `http://127.0.0.1:${port}`, currentVersion: '1.0.0', dataDir })
  log(`1.0.0 -> 1.1.0：applied=${u1.applied} step=${u1.step}`)
  const pointer = JSON.parse(fs.readFileSync(path.join(dataDir, 'current.json'), 'utf8'))
  log(`current.json -> version=${pointer.version} size=${pointer.size} 文件存在=${fs.existsSync(path.join(pointer.dir, 'payload.bin'))}`)

  const u2 = await checkAndApplyUpdate({ baseUrl: `http://127.0.0.1:${port}`, currentVersion: '1.1.0', dataDir })
  log(`同版本再检查：applied=${u2.applied} reason=${u2.reason}`)

  // 篡改清单：拿一个假签名
  const fakeSig = Buffer.from('ab'.repeat(32), 'hex')
  log(`坏签名：verify=${crypto.verify(null, Buffer.from(`1.1.0|${latest.sha256}`), publicKey, fakeSig)}`)

  // 篡改包体：哈希校验拦住
  const res = await fetch(`http://127.0.0.1:${port}/payload-tampered.bin`)
  const bad = Buffer.from(await res.arrayBuffer())
  log(`包体被改 1 个字节：sha256 一致=${sha256(bad) === latest.sha256}`)

  server.close()
  safeWin.destroy()
  log(`DATA_DIR ${dataDir}`)
  app.quit()
}).catch((e) => { console.error('FATAL', e); app.exit(1) })