// 73.1 安全基线示例站点：CSP / HttpOnly Cookie / SRI / postMessage 同源校验
const http = require('node:http')
const fs = require('node:fs')
const path = require('node:path')

const CSP = {
  '/page-csp-block.html': "default-src 'self'; script-src 'self'",
  '/page-csp-nonce.html': "default-src 'self'; script-src 'self' 'nonce-9f3a2c'",
}

function startServer({ root, port = 0 }) {
  const server = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://x')
    let p = url.pathname === '/' ? '/page-unsafe.html' : url.pathname
    const file = path.join(root, p)
    if (!file.startsWith(root) || !fs.existsSync(file)) { res.writeHead(404); return res.end('not found') }
    let body = fs.readFileSync(file)
    if (p === '/page-postmessage.html') body = Buffer.from(body.toString('utf8').replace(/PORT/g, String(server.address().port)))
    const headers = { 'content-type': p.endsWith('.js') ? 'text/javascript; charset=utf-8' : 'text/html; charset=utf-8' }
    if (CSP[p]) headers['content-security-policy'] = CSP[p]
    if (p === '/page-cookies.html') {
      headers['set-cookie'] = [
        'sid=abc123; HttpOnly; SameSite=Lax; Path=/',   // 脚本读不到，跨站 POST 不带
        'theme=dark; SameSite=Lax; Path=/',             // 脚本读得到
      ]
    }
    res.writeHead(200, headers)
    res.end(body)
  })
  return new Promise((resolve) => server.listen(port, '127.0.0.1', () => resolve({
    port: server.address().port,
    url: `http://127.0.0.1:${server.address().port}`,
    localhostUrl: `http://localhost:${server.address().port}`,
    close: () => new Promise((r) => server.close(r)),
  })))
}
module.exports = { startServer }