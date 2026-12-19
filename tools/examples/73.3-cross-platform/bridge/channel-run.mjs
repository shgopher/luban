// 拉起无头 Chrome，跑 channel.html 里的 iframe postMessage / MessageChannel 实测。
// 跑法：
//   node bridge/channel-run.mjs
// Linux / 容器：T73_CHROME=/usr/bin/chromium node bridge/channel-run.mjs
import { spawn } from 'node:child_process';
import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const CHROME = process.env.T73_CHROME || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
const PORT = Number(process.env.T73_PORT || 9500 + Math.floor(Math.random() * 200));
const HTTP_PORT = Number(process.env.T73_HTTP || 18500 + Math.floor(Math.random() * 300));
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const srv = http.createServer((req, res) => {
  const p = path.join(here, decodeURIComponent(req.url.split('?')[0]));
  fs.readFile(p, (err, buf) => {
    if (err) { res.writeHead(404); return res.end('not found'); }
    res.writeHead(200, { 'Content-Type': p.endsWith('.html') ? 'text/html; charset=utf-8' : 'application/octet-stream', 'Cache-Control': 'no-store' });
    res.end(buf);
  });
});
await new Promise((r) => srv.listen(HTTP_PORT, '127.0.0.1', r));

const dir = fs.mkdtempSync('/tmp/t733-chrome-');
const proc = spawn(CHROME, ['--headless=new', '--no-sandbox', '--disable-dev-shm-usage', '--disable-gpu',
  `--remote-debugging-port=${PORT}`, '--no-first-run', '--no-default-browser-check', `--user-data-dir=${dir}`, 'about:blank'], { stdio: 'ignore' });

try {
  let up = false;
  for (let i = 0; i < 60; i++) {
    try { const r = await fetch(`http://127.0.0.1:${PORT}/json/version`); if (r.ok) { up = true; break; } } catch {}
    await sleep(250);
  }
  if (!up) throw new Error('chrome 未就绪，检查 T73_CHROME');
  let page;
  for (let i = 0; i < 30; i++) {
    const list = await (await fetch(`http://127.0.0.1:${PORT}/json/list`)).json();
    page = list.find((t) => t.type === 'page');
    if (page) break;
    await sleep(250);
  }
  const ws = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((res, rej) => { ws.addEventListener('open', res, { once: true }); ws.addEventListener('error', rej, { once: true }); });
  let id = 0; const pending = new Map();
  ws.addEventListener('message', (ev) => {
    const m = JSON.parse(ev.data);
    if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
  });
  const send = (method, params = {}) => new Promise((res, rej) => {
    const i = ++id;
    const t = setTimeout(() => { pending.delete(i); rej(new Error(method + ' 超时')); }, 30000);
    pending.set(i, (m) => { clearTimeout(t); m.error ? rej(new Error(method + ': ' + m.error.message)) : res(m.result); });
    ws.send(JSON.stringify({ id: i, method, params }));
  });
  await send('Page.enable'); await send('Runtime.enable');
  await send('Page.navigate', { url: `http://127.0.0.1:${HTTP_PORT}/channel.html` });
  let result = null;
  for (let i = 0; i < 300; i++) {
    const r = await send('Runtime.evaluate', { returnByValue: true, expression: 'window.__result || null' });
    if (r.result && r.result.value) { result = r.result.value; break; }
    await sleep(500);
  }
  if (!result) throw new Error('等待结果超时');
  console.log(JSON.stringify(result, null, 2));
  ws.close();
} finally {
  proc.kill('SIGKILL');
  srv.close();
  await sleep(300);
  try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3, retryDelay: 200 }); } catch {}
}