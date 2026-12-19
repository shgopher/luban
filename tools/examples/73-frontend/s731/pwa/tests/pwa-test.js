// PWA / Service Worker 实测：用本机 Chrome（CDP）跑一遍
//   1) 首次加载：SW 安装、接管，壳与资源进 CacheStorage
//   2) 断网重载：导航来自缓存的 /index.html，/api/data 来自 SW 缓存（from=sw-cache）
//   3) 联网后重载：/assets/ 走 cache-first 不再回源（服务器命中数不涨），/api/ 走 network-first 拿到新版本
//   4) 发布新 SW 版本：第二次加载后新 SW 接管（controllerchange）
// 跑法：T73_CHROME="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" node tests/pwa-test.js
const fs = require('node:fs')
const path = require('node:path')
const os = require('node:os')
const { launch, connect, sleep } = require('../../../s735/tests/cdp.js')
const { startServer } = require('../server.js')

const SITE = path.join(__dirname, '..', 'site')
const tmpSite = fs.mkdtempSync(path.join(os.tmpdir(), 'luban-pwa-site-'))
fs.cpSync(SITE, tmpSite, { recursive: true })
const bumpSw = (version) => {
  const ip = path.join(tmpSite, 'index.html')
  fs.writeFileSync(ip, fs.readFileSync(ip, 'utf8').replace(/V\d+|__SW_VERSION__/g, version.toUpperCase()))
  const sp = path.join(tmpSite, 'sw.js')
  fs.writeFileSync(sp, fs.readFileSync(sp, 'utf8').replace(/const VERSION = 'v\d+'/, `const VERSION = '${version}'`))
}
// 让 index.html 里的占位符一开始就是 V1
bumpSw('v1')

;(async () => {
  const srv = await startServer({ root: tmpSite })
  const port = 9333
  const { proc } = await launch(port)
  const cdp = await connect(port)
  await cdp.send('Page.enable')
  await cdp.send('Runtime.enable')
  await cdp.send('Network.enable')

  console.log('== 1. 首次加载 ==')
  await cdp.navigate(srv.url + '/')
  await cdp.evaluate('navigator.serviceWorker.ready.then(() => true)')
  await sleep(500)
  console.log('sw controller =', await cdp.evaluate('navigator.serviceWorker.controller ? navigator.serviceWorker.controller.state : "none"'))
  console.log('caches =', await cdp.evaluate('caches.keys().then(k => k.join(","))'))
  console.log('cached urls =', await cdp.evaluate(`caches.open('v1').then(c => c.keys()).then(ks => ks.map(r => new URL(r.url).pathname).sort().join(","))`))
  console.log('api 文本 =', await cdp.evaluate('document.getElementById("api").textContent'))
  const hitsAfter1 = await (await fetch(srv.url + '/__stats')).json()
  // 第二次访问：这时页面已经被 SW 接管，/api/data 走 network-first 并被写进 SW 缓存
  await cdp.reload()
  await sleep(600)
  console.log('第二次访问 controller =', await cdp.evaluate('navigator.serviceWorker.controller ? "yes" : "no"'))
  console.log('二次访问后 cached urls =', await cdp.evaluate(`caches.open('v1').then(c => c.keys()).then(ks => ks.map(r => new URL(r.url).pathname).sort().join(","))`))

  console.log('== 2. 断网重载 ==')
  await srv.stop()                              // 把服务器停掉：页面和 Service Worker 都拿不到网络
  await sleep(300)
  await cdp.reload()
  await sleep(600)
  console.log('offline title =', await cdp.evaluate('document.title'))
  console.log('offline api =', await cdp.evaluate('document.getElementById("api").textContent'))
  console.log('offline shell =', await cdp.evaluate('document.getElementById("shell").textContent'))
  await srv.listen()                            // 网络恢复
  await sleep(200)

  console.log('== 3. 联网后重载：cache-first vs network-first ==')
  const before = await (await fetch(srv.url + '/__stats')).json()
  srv.bump(2)
  await cdp.reload()
  await sleep(600)
  console.log('online api =', await cdp.evaluate('document.getElementById("api").textContent'))
  const after = await (await fetch(srv.url + '/__stats')).json()
  const delta = (k) => (after.hits[k] || 0) - (before.hits[k] || 0)
  console.log(`本次重载服务器命中：/index.html +${delta('/index.html')} /assets/app.28b390f0.js +${delta('/assets/app.28b390f0.js')} /api/data +${delta('/api/data')}`)
  console.log(`累计命中：/index.html ${after.hits['/index.html']} /assets/app.28b390f0.js ${after.hits['/assets/app.28b390f0.js']}（首次预缓存之后没再涨）`)

  console.log('== 4. 发布新 SW 版本 v2 ==')
  bumpSw('v2') // 改 index.html 与 sw.js 的版本
  await sleep(300)
  await cdp.reload()
  await sleep(1200)
  await cdp.reload()
  await sleep(1200)
  console.log('title after update =', await cdp.evaluate('document.title'))
  console.log('caches after update =', await cdp.evaluate('caches.keys().then(k => k.join(","))'))
  console.log('controller 存在 =', await cdp.evaluate('!!navigator.serviceWorker.controller'))

  proc.kill('SIGKILL')
  await srv.stop()
  fs.rmSync(tmpSite, { recursive: true, force: true })
  console.log('首次加载后服务器命中：', JSON.stringify(hitsAfter1.hits))
})().catch((e) => { console.error('FAILED', e); process.exit(1) })