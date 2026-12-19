// 73.9 生产版服务端：一个真 HTTP 服务，带 ETag / If-Match / 幂等键 / SSE 推送。
// 只依赖 Node 内置模块。跑法：node prod/client.mjs（client 会自动起它）
import { createServer } from 'node:http'
import { setTimeout as sleep } from 'node:timers/promises'
import { randomUUID } from 'node:crypto'

export function startServer() {
  const rows = new Map([
    [42, { id: 42, status: 'pending', amount: 19900, version: 3 }],
  ])
  const stats = { gets: 0, writes: 0, conflicts: 0, duplicates: 0, events: 0 }
  const seenIdem = new Map()          // Idempotency-Key -> 响应体
  const sseClients = new Set()

  const etagOf = (row) => `"v${row.version}"`
  const broadcast = (row) => {
    stats.events++
    const msg = `event: order.updated\ndata: ${JSON.stringify({ id: row.id, version: row.version, status: row.status })}\n\n`
    for (const res of sseClients) res.write(msg)
  }
  const json = (res, code, body, headers = {}) => {
    res.writeHead(code, { 'content-type': 'application/json', 'cache-control': 'no-store', ...headers })
    res.end(JSON.stringify(body))
  }

  const server = createServer(async (req, res) => {
    const url = new URL(req.url, 'http://127.0.0.1')

    // 实时通道：Server-Sent Events（服务器单向推给浏览器的长连接）
    if (req.method === 'GET' && url.pathname === '/api/events') {
      res.writeHead(200, { 'content-type': 'text/event-stream', 'cache-control': 'no-store', connection: 'keep-alive' })
      res.write(': connected\n\n')
      sseClients.add(res)
      req.on('close', () => sseClients.delete(res))
      return
    }

    const m = url.pathname.match(/^\/api\/orders\/(\d+)$/)
    if (req.method === 'GET' && m) {
      stats.gets++
      const row = rows.get(Number(m[1]))
      const delay = Number(url.searchParams.get('delay') ?? 0) // 只给竞态实验用：人为拖慢这一次响应
      if (delay) await sleep(delay)
      if (!row) return json(res, 404, { error: 'not_found' })
      return json(res, 200, row, { etag: etagOf(row) })
    }

    const w = url.pathname.match(/^\/api\/orders\/(\d+)\/refund$/)
    if (req.method === 'POST' && w) {
      const id = Number(w[1])
      let body = ''
      for await (const chunk of req) body += chunk
      const patch = body ? JSON.parse(body) : {}
      const idem = req.headers['idempotency-key']
      if (idem && seenIdem.has(idem)) {
        stats.duplicates++
        return json(res, 200, { ...seenIdem.get(idem), duplicate: true })
      }
      const cur = rows.get(id)
      // 乐观锁（optimistic locking）：客户端带来它读到的版本，对不上就 409，绝不让后写的盖掉先写的
      if (req.headers['if-match'] !== etagOf(cur)) {
        stats.conflicts++
        return json(res, 409, { error: 'version_conflict', current: cur }, { etag: etagOf(cur) })
      }
      const next = { ...cur, ...patch, version: cur.version + 1 }
      rows.set(id, next)
      stats.writes++
      const out = { duplicate: false, row: next }
      if (idem) seenIdem.set(idem, out)
      broadcast(next)
      return json(res, 200, out, { etag: etagOf(next) })
    }

    json(res, 404, { error: 'not_found' })
  })

  return new Promise((resolve) => {
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address()
      resolve({
        url: `http://127.0.0.1:${port}`,
        stats,
        rows,
        async close() {
          for (const r of sseClients) r.end()
          await new Promise((r) => server.close(r))
        },
      })
    })
  })
}

export { randomUUID }