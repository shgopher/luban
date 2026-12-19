// 原理版：一个只用 Node 内置 http 的服务器，把「慢」做成可控变量。
// 三组对比：CSS 阻塞渲染 / 同步脚本与 defer、async / 改 left 与 transform 的布局次数。
// 慢资源用 ?ms=800 在服务端 sleep 800 ms 来模拟——不依赖网络抖动，手算就能对上。
const http = require('node:http');
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const shell = (head, body) => `<!doctype html><html><head><meta charset="utf-8">${head}</head>
<body>${body}
<script>window.parseDone = performance.now();</script></body></html>`;

const animPage = `<!doctype html><html><body style="margin:0">
<div id="box" style="position:absolute;top:10px;left:0;width:50px;height:50px;background:#c33"></div>
<script>
const box = document.getElementById('box');
const prop = new URLSearchParams(location.search).get('prop') || 'left';
let n = 0;
function step() {
  n++;
  if (prop === 'left') box.style.left = (n * 2) + 'px';
  else box.style.transform = 'translateX(' + (n * 2) + 'px)';
  if (n < 60) requestAnimationFrame(step); else window.animDone = true;   // 固定 60 帧
}
window.runAnim = () => requestAnimationFrame(step);
</script></body></html>`;

const thrashPage = `<!doctype html><html><body><div id="list"></div><script>
const list = document.getElementById('list');
for (let i = 0; i < 200; i++) { const d = document.createElement('div'); d.textContent = 'item ' + i; list.appendChild(d); }
window.runThrash = (bad) => {
  const els = [...list.children];
  if (bad) { for (let i = 0; i < 100; i++) { els[i].style.width = (100 + i) + 'px'; els[i].offsetHeight; } } // 写一次读一次
  else { for (let i = 0; i < 100; i++) els[i].style.width = (100 + i) + 'px'; list.offsetHeight; }          // 先写完再读
};
</script></body></html>`;

http.createServer(async (req, res) => {
  const url = new URL(req.url, 'http://local');
  const ms = Number(url.searchParams.get('ms') || 800);
  const send = (type, body) => { res.writeHead(200, { 'content-type': type, 'cache-control': 'no-store' }); res.end(body); };
  if (url.pathname === '/slow.css') { await sleep(ms); return send('text/css', '.x{color:red}'); }
  if (url.pathname === '/slow.js') { await sleep(ms); return send('application/javascript', 'window.slowRan = performance.now();'); }
  if (url.pathname === '/fast') return send('text/html', shell('', '<h1>商品列表</h1><p class="x">内容已到达</p>'));
  if (url.pathname === '/inline') return send('text/html', shell('<style>.x{color:red}</style>', '<h1>商品列表</h1><p class="x">内容已到达</p>'));
  if (url.pathname === '/css') return send('text/html', shell('<link rel="stylesheet" href="/slow.css?ms=800">', '<h1>商品列表</h1><p class="x">内容已到达</p>'));
  if (url.pathname === '/sync') return send('text/html', shell('<script src="/slow.js?ms=800"></script>', '<h1>商品列表</h1>'));
  if (url.pathname === '/defer') return send('text/html', shell('<script defer src="/slow.js?ms=800"></script>', '<h1>商品列表</h1>'));
  if (url.pathname === '/async') return send('text/html', shell('<script async src="/slow.js?ms=800"></script>', '<h1>商品列表</h1>'));
  if (url.pathname === '/anim') return send('text/html', animPage);
  if (url.pathname === '/thrash') return send('text/html', thrashPage);
  res.writeHead(404); res.end('not found');
}).listen(3100, '127.0.0.1', () => console.log('ready: :3100/fast /inline /css /sync /defer /async /anim /thrash'));