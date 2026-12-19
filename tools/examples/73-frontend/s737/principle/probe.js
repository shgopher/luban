// 自包含探针：拉起 headless Chromium -> CDP 测量 -> 关闭。只用 Node 22 内置模块（fetch / WebSocket）。
// 用法：node probe.js            （默认读 http://127.0.0.1:3100 上的 server.js）
// Linux / 容器里用 T737_CHROME 指向 chromium 可执行文件。
const { spawn } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const CHROME = process.env.T737_CHROME || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
const BASE = process.env.T737_BASE || 'http://127.0.0.1:3100';
const PORT = Number(process.env.T737_PORT || 9500 + Math.floor(Math.random() * 200));
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function launch() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 't737-chrome-'));
  const proc = spawn(CHROME, ['--headless=new', '--no-sandbox', '--disable-dev-shm-usage',
    '--disable-gpu', '--no-first-run', '--no-default-browser-check',
    `--remote-debugging-port=${PORT}`, `--user-data-dir=${dir}`, 'about:blank'], { stdio: 'ignore' });
  for (let i = 0; i < 50; i++) {
    try { const r = await fetch(`http://127.0.0.1:${PORT}/json/version`); if (r.ok) break; } catch {}
    await sleep(200);
  }
  for (let i = 0; i < 25; i++) {
    try { const l = await (await fetch(`http://127.0.0.1:${PORT}/json/list`)).json(); if (l.some((t) => t.type === 'page')) break; } catch {}
    await sleep(200);
  }
  return { proc, dir };
}

async function connect() {
  const list = await (await fetch(`http://127.0.0.1:${PORT}/json/list`)).json();
  const page = list.find((t) => t.type === 'page');
  const ws = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((res, rej) => { ws.addEventListener('open', res, { once: true }); ws.addEventListener('error', rej, { once: true }); });
  let id = 0; const pending = new Map();
  ws.addEventListener('message', (ev) => {
    const m = JSON.parse(ev.data);
    if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
  });
  const send = (method, params = {}) => new Promise((res, rej) => {
    const i = ++id;
    const t = setTimeout(() => { pending.delete(i); rej(new Error(method + ' 超时')); }, 20000);
    pending.set(i, (m) => { clearTimeout(t); m.error ? rej(new Error(method + ': ' + m.error.message)) : res(m.result); });
    ws.send(JSON.stringify({ id: i, method, params }));
  });
  return { ws, send };
}

async function evalJS(send, expression) {
  const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.text + ' ' + JSON.stringify(r.exceptionDetails.exception || {}));
  return r.result.value;
}

async function waitFor(send, expr, timeoutMs = 15000) {
  const t0 = Date.now();
  while (Date.now() - t0 < timeoutMs) {
    try { if (await evalJS(send, expr)) return true; } catch {}
    await sleep(100);
  }
  return false;
}

async function navTiming(send, url) {
  await send('Network.setCacheDisabled', { cacheDisabled: true });
  await send('Page.navigate', { url });
  await waitFor(send, `document.readyState === 'complete' && !!window.parseDone`);
  await waitFor(send, `performance.getEntriesByType('paint').some((p) => p.name === 'first-contentful-paint')`, 3000);
  await sleep(50);
  return evalJS(send, `(() => {
    const nav = performance.getEntriesByType('navigation')[0] || {};
    const paint = performance.getEntriesByType('paint');
    const fcp = paint.find((p) => p.name === 'first-contentful-paint');
    const r = (k) => Math.round(nav[k] || 0);
    return { respStart: r('responseStart'), dcl: r('domContentLoadedEventEnd'), load: r('loadEventEnd'),
      fcp: fcp ? Math.round(fcp.startTime) : null,
      parseDone: Math.round(window.parseDone || 0), slowRan: Math.round(window.slowRan || 0) };
  })()`);
}

async function metrics(send) {
  const { metrics: list } = await send('Performance.getMetrics');
  const m = {}; for (const x of list) m[x.name] = x.value; return m;
}

async function animMetric(send, url) {
  await send('Page.navigate', { url });
  await waitFor(send, `document.readyState === 'complete' && typeof window.runAnim === 'function'`);
  const a = await metrics(send);
  await evalJS(send, 'window.runAnim()');
  for (let i = 0; i < 100; i++) { if (await evalJS(send, '!!window.animDone')) break; await sleep(50); }
  const b = await metrics(send);
  return { layoutCount: Math.round(b.LayoutCount - a.LayoutCount), styleRecalc: Math.round(b.RecalcStyleCount - a.RecalcStyleCount),
    layoutMs: +(1000 * (b.LayoutDuration - a.LayoutDuration)).toFixed(2) };
}

async function thrashMetric(send, url, bad) {
  await send('Page.navigate', { url });
  await waitFor(send, `document.readyState === 'complete' && typeof window.runThrash === 'function'`);
  const a = await metrics(send);
  await evalJS(send, `window.runThrash(${bad})`);
  const b = await metrics(send);
  return { layoutCount: Math.round(b.LayoutCount - a.LayoutCount), styleRecalc: Math.round(b.RecalcStyleCount - a.RecalcStyleCount),
    layoutMs: +(1000 * (b.LayoutDuration - a.LayoutDuration)).toFixed(2) };
}

const median = (a) => { const s = [...a].sort((x, y) => x - y); return s[Math.floor(s.length / 2)]; };

(async () => {
  const { proc, dir } = await launch();
  const { ws, send } = await connect();
  await send('Page.enable'); await send('Runtime.enable'); await send('Network.enable'); await send('Performance.enable');
  const out = {};
  for (const route of ['/fast', '/inline', '/css', '/sync', '/defer', '/async']) {
    const rows = [];
    for (let i = 0; i < 4; i++) { const r = await navTiming(send, BASE + route); if (i > 0) rows.push(r); } // 第 1 次热身
    const agg = {}; for (const k of Object.keys(rows[0])) agg[k] = median(rows.map((r) => r[k] ?? 0));
    out[route] = agg;
  }
  const anim = {};
  for (const prop of ['left', 'transform']) anim[prop] = await animMetric(send, `${BASE}/anim?prop=${prop}`);
  out['/anim'] = anim;
  out['/thrash bad'] = await thrashMetric(send, `${BASE}/thrash`, true);
  out['/thrash good'] = await thrashMetric(send, `${BASE}/thrash`, false);
  console.log(JSON.stringify(out, null, 1));
  ws.close(); proc.kill('SIGKILL'); await sleep(300);
  fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
})().catch((e) => { console.error('ERR', e.stack || e.message); process.exit(1); });