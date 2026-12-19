// 73.9 原理版：不用任何框架，一百多行把前端状态管理里最要命的五件事跑一遍：
//   1) 新鲜 / 过期 / 失效（stale-while-revalidate）
//   2) 并发去重 + 晚到响应不覆盖新值
//   3) 乐观更新失败要回滚
//   4) 离线队列 + 幂等键重放
//   5) 版本冲突：两个人改同一单，后到的不能把先到的盖掉
//
// 跑法：node principle/state.mjs
import { setTimeout as sleep } from 'node:timers/promises'

// ---------------------------------------------------------------- 一台假服务器
// 只做文章里需要的那几件事：按 key 给数据（可加延迟）、接受带版本的写、按幂等键去重。
class FakeServer {
  constructor() {
    this.rows = new Map([
      ['order:42', { id: 42, status: 'pending', amount: 19900, version: 3 }],
    ])
    this.hits = 0            // GET 次数：用来证明缓存有没有真的省掉请求
    this.writes = []         // 实际生效的写
    this.seenIdem = new Map()// 幂等键 -> 那次提交的结果
    this.delay = new Map()   // key -> 毫秒
    this.failNext = false
  }

  async get(key) {
    this.hits++
    const snap = structuredClone(this.rows.get(key)) // 请求发出的那一刻取快照
    const d = this.delay.get(key) ?? 5
    if (d) await sleep(d)
    return snap
  }

  // 写：必须带 If-Match 版本，版本对不上回 409
  async write(key, patch, ifMatch, idemKey) {
    if (idemKey && this.seenIdem.has(idemKey)) return { status: 200, duplicate: true, row: this.seenIdem.get(idemKey) }
    if (this.failNext) { this.failNext = false; return { status: 500, error: 'boom' } }
    const cur = this.rows.get(key)
    if (ifMatch !== cur.version) return { status: 409, error: 'version_conflict', current: structuredClone(cur) }
    const next = { ...cur, ...patch, version: cur.version + 1 }
    this.rows.set(key, next)
    this.writes.push({ key, patch, version: next.version })
    if (idemKey) this.seenIdem.set(idemKey, structuredClone(next))
    return { status: 200, duplicate: false, row: structuredClone(next) }
  }
}

// ---------------------------------------------------------------- 客户端缓存（原理版）
class QueryStore {
  constructor(server, { staleTime = 30 } = {}) {
    this.server = server
    this.staleTime = staleTime   // 毫秒；这里把 1 秒当 30 秒用，方便跑
    this.cache = new Map()       // key -> { data, at }
    this.seq = new Map()         // key -> 最新一次请求的编号
    this.inflight = new Map()    // key -> 正在飞的 Promise（并发去重）
    this.fetches = 0
  }

  isFresh(key, now) {
    const e = this.cache.get(key)
    return !!e && now - e.at < this.staleTime
  }

  // 读：新鲜就直接给；过期先给旧的、同时在后台刷新（stale-while-revalidate）
  async read(key, repaint) {
    if (this.isFresh(key, Date.now())) {
      return { data: this.cache.get(key).data, from: 'cache' }
    }
    const stale = this.cache.get(key)
    const p = this.refresh(key, false)
    if (stale) {
      p.then((r) => { if (!r.dropped) repaint?.(this.cache.get(key).data) })
      return { data: stale.data, from: 'stale' } // 旧的先给人看，不等网络
    }
    const r = await p
    return { data: r.data, from: 'network' }
  }

  // refetch：用户主动拉新的（或写完失效后），不管有没有在飞的请求，都开一次新请求
  refetch(key) { return this.refresh(key, true) }

  refresh(key, force) {
    if (!force && this.inflight.has(key)) return this.inflight.get(key) // 同一 key 同时只发一次
    const my = (this.seq.get(key) ?? 0) + 1
    this.seq.set(key, my)
    this.fetches++
    const p = this.server.get(key).then((data) => {
      // 关键一行：如果这段时间里又发起了更新的请求（编号变了），这个晚到的旧响应必须丢掉
      if (this.seq.get(key) !== my) return { data: this.cache.get(key)?.data, dropped: true }
      this.cache.set(key, { data, at: Date.now() })
      return { data, dropped: false }
    }).finally(() => { if (this.inflight.get(key) === p) this.inflight.delete(key) })
    this.inflight.set(key, p)
    return p
  }

  // 写完之后只做一件事：让受影响的 key 过期，下一次读自然会去拿新的
  invalidate(key) {
    const e = this.cache.get(key)
    if (e) this.cache.set(key, { ...e, at: 0 })
  }
}

// ---------------------------------------------------------------- 1) 新鲜 / 过期 / 失效
console.log('== 1. 新鲜 / 过期 / 失效 ==')
{
  const s = new FakeServer()
  const store = new QueryStore(s, { staleTime: 30 })
  const a = await store.read('order:42')
  console.log(`read#1 from=${a.from} fetches=${store.fetches} version=${a.data.version}`)
  const b = await store.read('order:42')
  console.log(`read#2 from=${b.from} fetches=${store.fetches} version=${b.data.version}`)
  await sleep(40) // 超过 staleTime
  s.rows.get('order:42').version = 4 // 这期间服务器上数据变了
  let painted = null
  const c = await store.read('order:42', (d) => { painted = d.version })
  await sleep(20)
  console.log(`read#3 from=${c.from} fetches=${store.fetches} 先给人看 version=${c.data.version} 后台刷新后重画 version=${painted}`)
  s.rows.get('order:42').version = 5 // 又变了；这次写完主动失效
  store.invalidate('order:42')
  const d = await store.read('order:42', () => {})
  await sleep(20)
  const e = await store.read('order:42')
  console.log(`invalidate 后立刻读 from=${d.from} 人看到 version=${d.data.version}；后台刷新后再读 from=${e.from} version=${e.data.version} fetches=${store.fetches}`)
}

// ---------------------------------------------------------------- 2) 并发去重 + 晚到响应
console.log('== 2. 并发去重 + 晚到响应不覆盖新值 ==')
{
  const s = new FakeServer()
  s.delay.set('order:42', 40)
  const store = new QueryStore(s, { staleTime: 0 })
  const [r1, r2, r3] = await Promise.all([store.read('order:42'), store.read('order:42'), store.read('order:42')])
  console.log(`3 个组件同时读同一 key：网络请求=${store.fetches} 三个结果版本一致=${r1.data.version === r2.data.version && r2.data.version === r3.data.version} version=${r1.data.version}`)

  // 竞态：第一次慢（90ms 回 version=3），中途数据变成 version=4、第二次 5ms 就回，先发的那次晚到
  const slow = new FakeServer()
  const st = new QueryStore(slow, { staleTime: 0 })
  await st.read('order:42')            // 先装进缓存
  slow.delay.set('order:42', 90)
  const p1 = st.refetch('order:42')    // 编号 1，慢，带的是 version=3 的快照
  await sleep(5)
  slow.rows.get('order:42').version = 4
  slow.delay.set('order:42', 5)
  const p2 = st.refetch('order:42')    // 编号 2，快，带的是 version=4
  const [x1, x2] = await Promise.all([p1, p2])
  console.log(`先发晚到：快请求 dropped=${x2.dropped} version=${x2.data.version}；慢请求 dropped=${x1.dropped}；最终缓存 version=${st.cache.get('order:42').data.version}`)

  // 对照：没有编号保护的朴素实现
  const naive = { cache: null }
  const slowGet = async () => { await sleep(60); return { version: 3 } }
  const fastGet = async () => { await sleep(5); return { version: 4 } }
  await Promise.all([
    slowGet().then((d) => { naive.cache = d }),
    fastGet().then((d) => { naive.cache = d }),
  ])
  console.log(`朴素实现（无编号）：最后缓存 version=${naive.cache.version}（新值 4 被晚到的旧值 3 盖掉）`)
}

// ---------------------------------------------------------------- 3) 乐观更新 + 回滚
console.log('== 3. 乐观更新失败要回滚 ==')
{
  const s = new FakeServer()
  const store = new QueryStore(s, { staleTime: 30 })
  await store.read('order:42')
  const prev = structuredClone(store.cache.get('order:42').data)
  store.cache.set('order:42', { data: { ...prev, status: 'refunding' }, at: Date.now() }) // 先改 UI
  console.log(`点了退款那一刻：UI status=${store.cache.get('order:42').data.status}`)
  s.failNext = true
  const res = await s.write('order:42', { status: 'refunding' }, prev.version, 'idem-r1')
  if (res.status !== 200) {
    store.cache.set('order:42', { data: prev, at: 0 }) // 失败：回滚并让它过期
    console.log(`服务端返回 ${res.status}：回滚后 status=${store.cache.get('order:42').data.status}，缓存已标过期`)
  }
  await store.read('order:42', () => {})
  await sleep(20)
  const r = await store.read('order:42')
  console.log(`后台重读后 from=${r.from} status=${r.data.status} version=${r.data.version}`)
}

// ---------------------------------------------------------------- 4) 离线队列 + 幂等键
console.log('== 4. 离线队列 + 幂等键重放 ==')
{
  const s = new FakeServer()
  const patch = { status: 'refunded' }
  const q = [1, 2, 3].map((i) => ({ key: 'order:42', patch, idem: `idem-${i}` }))
  for (const op of q) await s.write(op.key, op.patch, s.rows.get(op.key).version, op.idem)
  const firstPass = s.writes.length
  let dup = 0
  for (const op of q) { const r = await s.write(op.key, op.patch, s.rows.get(op.key).version, op.idem); if (r.duplicate) dup++ }
  console.log(`带幂等键：首轮生效=${firstPass} 同一批重发 3 条被判重复=${dup} 服务端总生效=${s.writes.length}`)

  const s2 = new FakeServer()
  for (let i = 0; i < 3; i++) await s2.write('order:42', patch, s2.rows.get('order:42').version, null)
  for (let i = 0; i < 3; i++) await s2.write('order:42', patch, s2.rows.get('order:42').version, null)
  console.log(`无幂等键：同一批重发后服务端总生效=${s2.writes.length}（应为 3，实际 6）`)
}

// ---------------------------------------------------------------- 5) 版本冲突
console.log('== 5. 版本冲突：后写的不能盖掉先写的 ==')
{
  const s = new FakeServer()
  const a = await s.get('order:42')   // 运营 A 的页面：version=3
  const b = await s.get('order:42')   // 运营 B 的页面：version=3
  const wa = await s.write('order:42', { status: 'cancelled' }, a.version, 'idem-A')
  console.log(`A 先写 If-Match=${a.version} -> ${wa.status} 新版本=${wa.row.version} status=${wa.row.status}`)
  const wb = await s.write('order:42', { status: 'pending' }, b.version, 'idem-B')
  console.log(`B 后写 If-Match=${b.version} -> ${wb.status} ${wb.error} 服务端当前 status=${s.rows.get('order:42').status}`)
  const fresh = await s.get('order:42')
  console.log(`B 重新读得到 version=${fresh.version} status=${fresh.status}（再写就得基于它）`)
}