// 页面脚本：注册 SW，并把 /api/data 拉回来显示。资源本身走 /assets/ 的 cache-first。
if ('serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js')

const out = document.getElementById('api')
fetch('/api/data')
  .then((r) => r.json())
  .then((d) => { out.textContent = 'api: version=' + d.version + ' from=' + d.from })
  .catch(() => { out.textContent = 'api: 请求失败' })
window.__appLoaded = true
