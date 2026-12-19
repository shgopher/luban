// 样式隔离的最小验证：同一份 .btn 定义，分别在「全局 style」与「Shadow DOM」里挂两次，
// 读 A 按钮最终的计算背景色。自包含（无第三方依赖），用 Node 22 的全局 WebSocket。
// 跑法：T73_CHROME=/path/to/chrome node check-style.js /path/to/site
const { spawn } = require('node:child_process');
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');

const CHROME = process.env.T73_CHROME;
const PORT = 9700 + Math.floor(Math.random() * 100);
const HTTP_PORT = 18700 + Math.floor(Math.random() * 100);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function startServer(root) {
  const types = { '.html': 'text/html; charset=utf-8', '.js': 'application/javascript', '.json': 'application/json' };
  const srv = http.createServer((req, res) => {
    const p = path.join(root, decodeURIComponent(req.url.split('?')[0]));
    fs.readFile(p, (err, buf) => {
      if (err) { res.writeHead(404); return res.end('not found'); }
      res.writeHead(200, { 'content-type': types[path.extname(p)] || 'application/octet-stream' });
      res.end(buf);
    });
  });
  return new Promise((r) => srv.listen(HTTP_PORT, '127.0.0.1', () => r(srv)));
}

(async () => {
  const root = process.argv[2] || '.';
  const srv = await startServer(root);

  const dir = fs.mkdtempSync('/tmp/t73chk-');
  const proc = spawn(CHROME, ['--headless=new', '--no-sandbox', '--disable-dev-shm-usage', '--disable-gpu',
    `--remote-debugging-port=${PORT}`, '--no-first-run', `--user-data-dir=${dir}`, 'about:blank'], { stdio: 'ignore' });

  for (let i = 0; i < 60; i++) {
    try { const r = await fetch(`http://127.0.0.1:${PORT}/json/version`); if (r.ok) break; } catch {}
    await sleep(500);
  }
  await sleep(1000);
  const list = await (await fetch(`http://127.0.0.1:${PORT}/json/list`)).json();
  const page = list.find((t) => t.type === 'page');
  const ws = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((res, rej) => {
    ws.addEventListener('open', res, { once: true });
    ws.addEventListener('error', rej, { once: true });
  });
  let id = 0;
  const pending = new Map();
  ws.addEventListener('message', (ev) => {
    const m = JSON.parse(ev.data);
    if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
  });
  const send = (method, params = {}) => new Promise((res, rej) => {
    const i = ++id;
    const t = setTimeout(() => { pending.delete(i); rej(new Error(method + ' 超时')); }, 60000);
    pending.set(i, (m) => { clearTimeout(t); m.error ? rej(new Error(m.method + ': ' + m.error.message)) : res(m.result); });
    ws.send(JSON.stringify({ id: i, method, params }));
  });

  await send('Page.enable');
  await send('Runtime.enable');

  for (const file of ['/mf/style-global.html', '/mf/style-shadow.html']) {
    await send('Page.navigate', { url: `http://127.0.0.1:${HTTP_PORT}${file}` });
    await sleep(1500);
    const r = await send('Runtime.evaluate', {
      returnByValue: true,
      expression: `(() => {
        const a = document.querySelector('#a .btn') ||
                  document.querySelector('#a').shadowRoot.querySelector('.btn');
        const b = document.querySelector('#b .btn') ||
                  document.querySelector('#b').shadowRoot.querySelector('.btn');
        return {
          file: location.pathname,
          a_bg: getComputedStyle(a).backgroundColor,
          b_bg: getComputedStyle(b).backgroundColor,
          shadowRoot存在: document.querySelector('#a').shadowRoot ? 'yes' : 'no',
        };
      })()`,
    });
    console.log(JSON.stringify(r.result.value));
  }

  ws.close();
  proc.kill('SIGKILL');
  srv.close();
  fs.rmSync(dir, { recursive: true, force: true });
  process.exit(0);
})().catch((e) => { console.error('ERR', e.message); process.exit(1); });