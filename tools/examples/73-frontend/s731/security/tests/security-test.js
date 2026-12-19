// 前端安全基线实测：用本机 Chrome（CDP）逐条验证
//   1) 无 CSP：内联脚本跑
//   2) CSP script-src 'self'：内联被拦、外部同源脚本照跑、securitypolicyviolation 收到记录
//   3) CSP nonce：带对 nonce 的内联跑、没带的不跑
//   4) SRI：哈希对不上不执行、对得上执行
//   5) Cookie：HttpOnly 的读不到，非 HttpOnly 的读得到
//   6) postMessage：跨源 iframe 发来的消息被丢，同源 iframe 的收下
// 跑法：./run.sh 或 T73_CHROME=... node tests/security-test.js
const path = require('node:path')
const { launch, connect, sleep } = require('../../../s735/tests/cdp.js')
const { startServer } = require('../server.js')

const SITE = path.join(__dirname, '..', 'site')

;(async () => {
  const srv = await startServer({ root: SITE })
  const cp = 9345
  const { proc } = await launch(cp)
  const cdp = await connect(cp)
  await cdp.send('Page.enable')
  await cdp.send('Runtime.enable')
  // 在新文档开始前挂一个 CSP 违规收集器（CDP 注入的脚本不受页面 CSP 限制）
  await cdp.send('Page.addScriptToEvaluateOnNewDocument', {
    source: `window.__violations = []; document.addEventListener('securitypolicyviolation', e => window.__violations.push(e.violatedDirective + ' blocked=' + (e.blockedURI||'inline')));`,
  })

  console.log('== 1. 无 CSP ==')
  await cdp.navigate(srv.url + '/page-unsafe.html')
  console.log('inline ran =', await cdp.evaluate('window.ran || "undefined"'), '| external =', await cdp.evaluate('window.__ext || "undefined"'))

  console.log('== 2. CSP: script-src \'self\' ==')
  await cdp.navigate(srv.url + '/page-csp-block.html')
  console.log('inline ran =', await cdp.evaluate('window.ran || "undefined"'), '| external =', await cdp.evaluate('window.__ext || "undefined"'))
  console.log('violations =', await cdp.evaluate('JSON.stringify(window.__violations)'))

  console.log("== 3. CSP: script-src 'self' 'nonce-9f3a2c' ==")
  await cdp.navigate(srv.url + '/page-csp-nonce.html')
  console.log('nonce inline =', await cdp.evaluate('window.ranNonce || "undefined"'), '| no-nonce inline =', await cdp.evaluate('window.ranNoNonce || "undefined"'))
  console.log('violations =', await cdp.evaluate('JSON.stringify(window.__violations)'))

  console.log('== 4. SRI ==')
  await cdp.navigate(srv.url + '/page-sri.html')
  console.log('坏哈希页面 external =', await cdp.evaluate('window.__ext || "undefined"'))
  await cdp.navigate(srv.url + '/page-sri-good.html')
  console.log('好哈希页面 external =', await cdp.evaluate('window.__ext || "undefined"'))

  console.log('== 5. Cookie: HttpOnly / SameSite ==')
  await cdp.navigate(srv.url + '/page-cookies.html')
  console.log('document.cookie =', await cdp.evaluate('document.cookie'))
  const cookies = await cdp.send('Network.getAllCookies').catch(() => null)
  if (cookies) console.log('浏览器里真实存在的 cookie =', cookies.cookies.map((c) => `${c.name}(httpOnly=${c.httpOnly},sameSite=${c.sameSite})`).join(', '))

  console.log('== 6. postMessage: 只认同源 ==')
  await cdp.navigate(srv.localhostUrl + '/page-postmessage.html')
  await sleep(800)
  console.log('accepted =', await cdp.evaluate('JSON.stringify(window.__accepted)'))
  console.log('top origin =', await cdp.evaluate('location.origin'), '| cross iframe origin =', await cdp.evaluate("document.getElementById('cross').src"))

  proc.kill('SIGKILL')
  await srv.close()
  process.exit(0)
})().catch((e) => { console.error('FAILED', e); process.exit(1) })