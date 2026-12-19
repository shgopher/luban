// 73.9 生产版客户端：真实的 @tanstack/query-core 5.108.8 + 真 HTTP（ETag / If-Match / 幂等键 / SSE）。
// 跑法：node prod/client.mjs
import { QueryClient, QueryObserver } from '@tanstack/query-core'
import { startServer, randomUUID } from './server.mjs'
import { setTimeout as sleep } from 'node:timers/promises'

const srv = await startServer()
const KEY = ['order', 42]

const http = async (path, init) => {
  const r = await fetch(srv.url + path, init)
  const body = await r.json()
  return { status: r.status, etag: r.headers.get('etag'), body }
}
const fetchOrder = async ({ queryKey, signal }) => {
  const [, id] = queryKey
  const r = await fetch(`${srv.url}/api/orders/${id}`, { signal })
  if (!r.ok) throw new Error(`HTTP ${r.status}`)
  return r.json()
}
const refund = (id, patch, etag, idemKey) =>
  http(`/api/orders/${id}/refund`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', 'if-match': etag ?? '', ...(idemKey ? { 'idempotency-key': idemKey } : {}) },
    body: JSON.stringify(patch),
  })

const newClient = (staleTime) => new QueryClient({
  defaultOptions: { queries: { staleTime, retry: false, gcTime: 60_000 } },
})

// ---------------------------------------------------------------- 1) 缓存命中与失效
console.log('== 1. 缓存命中与失效 ==')
{
  const qc = newClient(300)
  const a = await qc.fetchQuery({ queryKey: KEY, queryFn: fetchOrder })
  const afterFirst = srv.stats.gets
  const b = await qc.fetchQuery({ queryKey: KEY, queryFn: fetchOrder })
  const afterSecond = srv.stats.gets
  console.log(`首次 fetchQuery version=${a.version} 服务端 GET=${afterFirst}；300ms 内再读 version=${b.version} 服务端 GET=${afterSecond}（命中缓存）`)
  await qc.invalidateQueries({ queryKey: KEY })
  const c = await qc.fetchQuery({ queryKey: KEY, queryFn: fetchOrder })
  console.log(`invalidateQueries 之后再读 version=${c.version} 服务端 GET=${srv.stats.gets}（多 1 次网络）`)
}

// ---------------------------------------------------------------- 2) stale-while-revalidate
console.log('== 2. stale-while-revalidate：先给旧的，再重画 ==')
{
  const qc = newClient(50)
  const seen = []
  const observer = new QueryObserver(qc, { queryKey: KEY, queryFn: fetchOrder, staleTime: 50, retry: false })
  const unsub = observer.subscribe((res) => {
    if (res.data) seen.push(`v${res.data.version}${res.isFetching ? '(fetching)' : ''}`)
  })
  await sleep(60)
  srv.rows.get(42).version = 4 // 服务器上数据变了（另一个运营改的）
  const p = observer.refetch() // 过期后重拉：data 仍是 v3，isFetching=true，回来后变 v4
  await sleep(3)
  const mid = observer.getCurrentResult()
  console.log(`重拉中途：data.version=${mid.data.version} isFetching=${mid.isFetching} isStale=${mid.isStale}`)
  await p
  const end = observer.getCurrentResult()
  console.log(`重拉结束：data.version=${end.data.version} isFetching=${end.isFetching}；订阅回调看到的状态序列=${seen.join(' -> ')}`)
  unsub()
}

// ---------------------------------------------------------------- 3) 并发去重
console.log('== 3. 并发去重 ==')
{
  const qc = newClient(0)
  const before = srv.stats.gets
  const rs = await Promise.all([1, 2, 3].map(() => qc.fetchQuery({ queryKey: KEY, queryFn: fetchOrder })))
  console.log(`3 个组件同时 fetchQuery 同一 key：服务端 GET 增加=${srv.stats.gets - before} 三次拿到同版本=${rs.every((r) => r.version === rs[0].version)}`)
}

// ---------------------------------------------------------------- 4) 竞态：晚到的旧响应
console.log('== 4. 竞态：先发晚到的响应不能覆盖新值 ==')
{
  const qc = newClient(0)
  let calls = 0
  // 第 1 次 200ms 回旧值 v4；第 2 次 10ms 回新值 v5。用 QueryObserver（useQuery 底下就是它）连续两次 refetch
  const queryFn = async () => { calls++; const my = calls; const base = await fetchOrder({ queryKey: KEY }); if (my === 1) return { ...base, version: 3 }; await sleep(my === 2 ? 200 : 10); return { ...base, version: my === 2 ? 4 : 5 } }
  const obs = new QueryObserver(qc, { queryKey: KEY, queryFn })
  await obs.refetch()                 // 首次：v3
  const p1 = obs.refetch()            // 慢请求 v4
  await sleep(10)
  const p2 = obs.refetch()            // 快请求 v5，顶掉还在飞的慢请求
  const [a, b] = await Promise.allSettled([p1, p2])
  await sleep(260)
  console.log(`慢请求（200ms 后才回 v4）被顶掉：p1 结果版本=${a.value?.data?.version} p2 结果版本=${b.value?.data?.version}；最终缓存 version=${qc.getQueryData(KEY)?.version}（旧值 4 没有盖掉新值 5）`)
}

// ---------------------------------------------------------------- 5) 乐观更新与回滚（IF-MATCH）
console.log('== 5. 乐观更新与回滚 ==')
{
  const qc = newClient(0)
  const cur = await qc.fetchQuery({ queryKey: KEY, queryFn: fetchOrder })
  console.log(`读到 version=${cur.version} status=${cur.status} etag="v${cur.version}"`)
  // 先改 UI（setQueryData），再发写；写成功再让缓存失效去拿服务端确认值
  qc.setQueryData(KEY, { ...cur, status: 'refunding' })
  console.log(`乐观改 UI：status=${qc.getQueryData(KEY).status}`)
  const ok = await refund(42, { status: 'refunded' }, `"v${cur.version}"`, 'idem-ok-1')
  await qc.invalidateQueries({ queryKey: KEY })
  const confirmed = await qc.fetchQuery({ queryKey: KEY, queryFn: fetchOrder })
  console.log(`写成功（HTTP ${ok.status}）重读：version=${confirmed.version} status=${confirmed.status}`)

  // 第二个人还拿着旧版本 → 409 → 回滚
  const tabB = { ...cur } // 另一标签页读到的是老的 v3
  qc.setQueryData(KEY, { ...tabB, status: 'pending' })
  const bad = await refund(42, { status: 'pending' }, `"v${tabB.version}"`, 'idem-bad-1')
  if (bad.status === 409) {
    await qc.invalidateQueries({ queryKey: KEY })
    const back = await qc.fetchQuery({ queryKey: KEY, queryFn: fetchOrder })
    console.log(`拿旧版本写 → HTTP ${bad.status} ${bad.body.error}；回滚并重读：version=${back.version} status=${back.status}`)
  }
}

// ---------------------------------------------------------------- 6) 实时同步：SSE 推变化 → 失效 → 重读
console.log('== 6. 实时同步：SSE 推的是「变化」，不是「数据」 ==')
{
  const qc = newClient(300)
  await qc.fetchQuery({ queryKey: KEY, queryFn: fetchOrder })
  const ac = new AbortController()
  const res = await fetch(srv.url + '/api/events', { signal: ac.signal })
  const reader = res.body.getReader()
  const dec = new TextDecoder()
  let buf = ''
  let invalidated = 0
  let t0 = 0
  const pump = (async () => {
    while (true) {
      const { value, done } = await reader.read()
      if (done) break
      buf += dec.decode(value, { stream: true })
      for (const evt of buf.split('\n\n')) {
        if (!evt.includes('event: order.updated')) continue
        const data = JSON.parse(evt.split('data: ')[1])
        invalidated++
        t0 = performance.now()
        await qc.invalidateQueries({ queryKey: ['order', data.id] })
        const fresh = await qc.fetchQuery({ queryKey: ['order', data.id], queryFn: fetchOrder })
        console.log(`收到 SSE：id=${data.id} version=${data.version} → invalidate(${invalidated}) → 重读 version=${fresh.version}（${(performance.now() - t0).toFixed(1)} ms）`)
      }
      buf = buf.slice(buf.lastIndexOf('\n\n') + 2)
    }
  })()
  await sleep(30)
  // 另一个客户端（比如运营后台）直接改了一单
  await refund(42, { status: 'approved' }, `"v${srv.rows.get(42).version}"`, 'idem-op-1')
  await sleep(120)
  console.log(`SSE 收到并触发失效次数=${invalidated} 缓存版本=${qc.getQueryData(KEY).version} status=${qc.getQueryData(KEY).status}`)
  ac.abort()
  pump.catch(() => {})
}

// ---------------------------------------------------------------- 7) 离线队列 + 幂等键
console.log('== 7. 离线队列 + 幂等键 ==')
{
  const writesBefore = srv.stats.writes
  const dupsBefore = srv.stats.duplicates
  const cur = srv.rows.get(42)
  const op = { path: '/refund', body: { status: 'closed' }, etag: `"v${cur.version}"`, idem: randomUUID() }
  // 第一次「发出去了但回包丢了」（模拟超时重试）：同一条 op 再发一次
  const r1 = await refund(42, op.body, op.etag, op.idem)
  const r2 = await refund(42, op.body, op.etag, op.idem) // 服务端按 Idempotency-Key 认出来，不再写
  console.log(`同一幂等键发两次：第一次 HTTP ${r1.status} duplicate=${r1.body.duplicate}；第二次 HTTP ${r2.status} duplicate=${r2.body.duplicate}；服务端写次数 +${srv.stats.writes - writesBefore} 判重复 +${srv.stats.duplicates - dupsBefore}`)

  const w3 = srv.stats.writes
  for (let i = 0; i < 2; i++) {
    const cur2 = srv.rows.get(42) // 每次都拿最新版本，保证两次写都通过版本校验
    await refund(42, { status: 'closed' }, `"v${cur2.version}"`, undefined)
  }
  console.log(`不带幂等键的同一请求发两次：服务端写次数 +${srv.stats.writes - w3}（重发了就该 1 次，实际 2 次）`)
}

await srv.close()
console.log(`服务端统计：GET=${srv.stats.gets} 写=${srv.stats.writes} 409 冲突=${srv.stats.conflicts} 幂等去重=${srv.stats.duplicates} SSE 事件=${srv.stats.events}`)
process.exit(0)