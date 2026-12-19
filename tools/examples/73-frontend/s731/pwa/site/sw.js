// Service Worker：两个策略各管一类资源。
// /assets/ 带内容哈希的文件：cache-first（缓存里有就不再问网络）。
// /api/：network-first，拿不到网络才退回缓存，并标出 from=sw-cache。
// 导航请求：network-first，断网退回缓存的 /index.html。
const VERSION = 'v1'
const SHELL = `/index.html`
const ASSETS = ['/assets/app.28b390f0.js']

self.addEventListener('install', (event) => {
  event.waitUntil((async () => {
    const cache = await caches.open(VERSION)
    await cache.addAll([SHELL, ...ASSETS])
    await self.skipWaiting()          // 新 SW 立刻进入 activate，不等旧页面关闭
  })())
})

self.addEventListener('activate', (event) => {
  event.waitUntil((async () => {
    const keys = await caches.keys()
    await Promise.all(keys.filter((k) => k !== VERSION).map((k) => caches.delete(k)))
    await self.clients.claim()        // 立刻接管现有页面
  })())
})

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url)
  if (url.pathname.startsWith('/api/')) {
    event.respondWith((async () => {
      try {
        const res = await fetch(event.request)
        const cache = await caches.open(VERSION)
        cache.put(event.request, res.clone())
        return res
      } catch {
        const cached = await caches.match(event.request)
        if (cached) {
          const body = await cached.json()
          const headers = { 'content-type': 'application/json', 'x-from': 'sw-cache' }
          return new Response(JSON.stringify({ ...body, from: 'sw-cache' }), { headers })
        }
        return new Response(JSON.stringify({ error: 'offline' }), { status: 503, headers: { 'content-type': 'application/json' } })
      }
    })())
    return
  }
  if (url.pathname.startsWith('/assets/')) {
    event.respondWith((async () => {
      const cached = await caches.match(event.request)
      if (cached) return cached
      const res = await fetch(event.request)
      const cache = await caches.open(VERSION)
      cache.put(event.request, res.clone())
      return res
    })())
    return
  }
  // 导航：network-first，断网退回缓存的壳
  event.respondWith((async () => {
    try {
      return await fetch(event.request)
    } catch {
      const cached = await caches.match(SHELL)
      return cached || new Response('offline', { status: 503 })
    }
  })())
})