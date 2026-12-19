// 最小 Service Worker：只演示「更新要靠 skipWaiting + clients.claim」
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', e => e.waitUntil(self.clients.claim()));
self.addEventListener('fetch', e => {
  // 导航请求 network-first：先回源拿入口，失败才退回缓存
  if (e.request.mode === 'navigate') {
    e.respondWith(fetch(e.request).catch(() => caches.match('/index.html')));
  }
});