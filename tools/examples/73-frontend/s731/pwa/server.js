// PWA 示例站点服务器：静态文件 + 一个会变版本的 /api/data，外加 /__stats 给测试读命中次数
const http = require('node:http')
const fs = require('node:fs')
const path = require('node:path')

const MIME = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.webmanifest': 'application/manifest+json', '.css': 'text/css' }

function startServer({ root, port = 0 }) {
  const stats = { hits: {} }
  let apiVersion = 1
  const bump = (v) => { apiVersion = v }
  const hit = (p) => { stats.hits[p] = (stats.hits[p] || 0) + 1 }

  const server = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://x')
    const p = url.pathname
    if (p === '/api/data') {
      hit('/api/data')
      res.writeHead(200, { 'content-type': 'application/json', 'cache-control': 'no-store' })
      return res.end(JSON.stringify({ version: apiVersion, from: 'network' }))
    }
    if (p === '/__stats') {
      res.writeHead(200, { 'content-type': 'application/json' })
      return res.end(JSON.stringify(stats))
    }
    if (p === '/__bump') {
      apiVersion = Number(url.searchParams.get('v') || apiVersion + 1)
      res.writeHead(200, { 'content-type': 'application/json' })
      return res.end(JSON.stringify({ apiVersion }))
    }
    const rel = p === '/' ? '/index.html' : p
    const file = path.join(root, rel)
    if (!file.startsWith(root) || !fs.existsSync(file)) { res.writeHead(404); return res.end('not found') }
    hit(rel)
    const ext = path.extname(file)
    const headers = { 'content-type': MIME[ext] || 'application/octet-stream' }
    if (rel === '/index.html' || rel === '/sw.js') headers['cache-control'] = 'no-cache'
    res.writeHead(200, headers)
    fs.createReadStream(file).pipe(res)
  })

  const listen = (p = 0) => new Promise((resolve) => server.listen(p, '127.0.0.1', () => resolve(server.address().port)))
  return listen(port).then((actualPort) => ({
    port: actualPort,
    url: `http://127.0.0.1:${actualPort}`,
    stats,
    bump,
    stop: () => new Promise((r) => server.close(r)),
    listen: () => listen(actualPort),   // 用同一个端口重新起来：假装网络恢复
  }))
}
module.exports = { startServer }