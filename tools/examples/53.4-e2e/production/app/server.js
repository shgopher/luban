// 被测应用：一个最小订单确认页 + 支付 API。
// 用真实的 node HTTP 服务，不用内存里的假对象——E2E 讲的是"用户从浏览器走完一条旅程"。
const http = require('http');

const PORT = Number(process.env.PORT || 3210);
// 故障注入开关：打开后 /api/pay 仍返回 200，但后端 status 不变（典型"只改了页面没改库"的 bug）。
const BREAK_BACKEND = process.env.BREAK_BACKEND === '1';

const orders = new Map();
let seq = 0;

function html(id, order, v2) {
  // v2 模拟一次前端改版：把"支付"按钮从第 2 行挪到第 3 行，并换掉 class 名。
  // 用第 n 个 div 定位的脆弱测试会挂；用 getByRole/getByTestId 的稳定测试不受影响。
  const rows = v2
    ? `<div class="promo">限时活动</div>
       <div class="field"><span>金额</span><span data-testid="total">${order.total}</span></div>
       <div class="field"><span>状态</span><span data-testid="status">${order.status}</span></div>
       <div class="field"><span>操作</span><button data-testid="pay">支付</button></div>`
    : `<div class="field"><span>金额</span><span data-testid="total">${order.total}</span></div>
       <div class="field"><span>操作</span><button data-testid="pay">支付</button></div>
       <div class="field"><span>状态</span><span data-testid="status">${order.status}</span></div>`;
  return `<!doctype html><html lang="zh"><head><meta charset="utf-8"><title>订单确认</title></head>
<body><main id="app">${rows}</main>
<script>
  document.querySelector('[data-testid="pay"]').addEventListener('click', async () => {
    const r = await fetch('/api/pay', {method:'POST', headers:{'content-type':'application/json'},
      body: JSON.stringify({id:${id}})});
    const j = await r.json();
    // 前端把英文状态翻成用户看得懂的中文文案再显示。
    if (r.ok) { const label = j.status === 'paid' ? '已支付' : j.status; document.querySelector('[data-testid="status"]').textContent = label; }
  });
</script></body></html>`;
}

const server = http.createServer((req, res) => {
  const url = new URL(req.url, `http://127.0.0.1:${PORT}`);
  if (req.method === 'POST' && url.pathname === '/api/orders') {
    let body = '';
    req.on('data', c => (body += c));
    req.on('end', () => {
      const inData = JSON.parse(body || '{}');
      seq++;
      const o = { id: seq, sku: inData.sku || 'book', qty: inData.qty || 1,
                  total: 1000 * (inData.qty || 1), status: 'created' };
      orders.set(seq, o);
      res.writeHead(201, { 'content-type': 'application/json' });
      res.end(JSON.stringify(o));
    });
    return;
  }
  if (req.method === 'POST' && url.pathname === '/api/pay') {
    let body = '';
    req.on('data', c => (body += c));
    req.on('end', () => {
      const id = Number(JSON.parse(body || '{}').id);
      const o = orders.get(id);
      if (o && !BREAK_BACKEND) o.status = 'paid'; // 正常路径：改后端库
      // 故障注入：接口谎报"已支付"（页面照样显示"已支付"），但库里 status 仍是 created。
      // 这是"页面看起来对、后端其实没改"的经典假阳性——只断言页面文字的用例会漏掉它。
      const reported = BREAK_BACKEND ? 'paid' : (o ? o.status : 'paid');
      res.writeHead(200, { 'content-type': 'application/json' });
      res.end(JSON.stringify({ ok: true, status: reported }));
    });
    return;
  }
  if (req.method === 'GET' && url.pathname.startsWith('/api/orders/')) {
    const id = Number(url.pathname.split('/').pop());
    res.writeHead(200, { 'content-type': 'application/json' });
    res.end(JSON.stringify(orders.get(id) || { status: 'missing' }));
    return;
  }
  if (req.method === 'GET' && url.pathname.startsWith('/orders/')) {
    const id = Number(url.pathname.split('/').pop());
    const o = orders.get(id) || { id, total: 2000, status: 'created' };
    res.writeHead(200, { 'content-type': 'text/html; charset=utf-8' });
    res.end(html(id, o, url.searchParams.get('v2') === '1'));
    return;
  }
  res.writeHead(404);
  res.end('not found');
});

server.listen(PORT, () => console.log(`server listening on ${PORT} BREAK_BACKEND=${BREAK_BACKEND}`));
