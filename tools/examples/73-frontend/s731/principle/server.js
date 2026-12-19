// 原理版：只用 Node 内置模块，不装任何框架、不装 React。
// 同一份数据，两个路由：/csr 只发空壳，/ssr 把列表在服务端就拼进 HTML。
// 跑法：node server.js  然后
//   curl -s 127.0.0.1:3000/csr | grep -c "条目 001"   -> 0
//   curl -s 127.0.0.1:3000/ssr | grep -c "条目 001"   -> 1
const http = require('node:http');

// 相当于「数据库里的 100 条记录」：两个路由读的是同一份
const items = Array.from({ length: 100 }, (_, i) => ({
  id: i + 1,
  title: `条目 ${String(i + 1).padStart(3, '0')} 的标题文本`,
  author: `作者-${((i + 1) % 7) + 1}`,
}));

const li = (it) => `<li><h2>${it.title}</h2><span>${it.author}</span></li>`;
const listHTML = (rows) => `<ul>${rows.map(li).join('')}</ul>`;

const server = http.createServer((req, res) => {
  if (req.url === '/csr') {
    // 先给一个空壳：浏览器拿到它时，一个 <li> 都没有
    res.writeHead(200, { 'content-type': 'text/html; charset=utf-8' });
    res.end(`<!doctype html><html><body><div id="root"></div>
<script>
fetch('/api/items').then(function (r) { return r.json(); }).then(function (d) {
  document.getElementById('root').innerHTML =
    '<ul>' + d.items.map(function (it) {
      return '<li><h2>' + it.title + '</h2><span>' + it.author + '</span></li>';
    }).join('') + '</ul>';
});
</script></body></html>`);
    return;
  }

  if (req.url === '/ssr') {
    // 同一份列表，在服务端拼进 HTML：浏览器拿到就能画
    res.writeHead(200, { 'content-type': 'text/html; charset=utf-8' });
    res.end(`<!doctype html><html><body><div id="root">${listHTML(items)}</div>
<script>/* 这一页没有交互，所以不需要水合；有交互时，这段脚本要把同一棵树再建一遍 */</script>
</body></html>`);
    return;
  }

  if (req.url === '/api/items') {
    res.writeHead(200, { 'content-type': 'application/json; charset=utf-8' });
    res.end(JSON.stringify({ items }));
    return;
  }

  res.writeHead(404);
  res.end('not found');
});

server.listen(3000, '127.0.0.1', () => {
  console.log('csr: http://127.0.0.1:3000/csr   ssr: http://127.0.0.1:3000/ssr');
});