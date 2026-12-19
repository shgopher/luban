// tests/cdp.js — 不依赖第三方库的最小 CDP 客户端（Node 22 内置 fetch / WebSocket）
const { spawn } = require('node:child_process');
const fs = require('node:fs');

const CHROME = process.env.T73_CHROME || '/ms-playwright/chromium-1148/chrome-linux/chrome';
const sleep = ms => new Promise(r => setTimeout(r, ms));

async function launch(port) {
  const dir = fs.mkdtempSync('/tmp/s735-chrome-');
  const proc = spawn(CHROME, ['--headless=new', '--no-sandbox', '--disable-dev-shm-usage',
    `--remote-debugging-port=${port}`, '--no-first-run', '--no-default-browser-check',
    `--user-data-dir=${dir}`, 'about:blank'], { stdio: 'ignore' });
  let up = false;
  for (let i = 0; i < 100; i++) {
    try { const r = await fetch(`http://127.0.0.1:${port}/json/version`); if (r.ok) { up = true; break; } } catch {}
    await sleep(200);
  }
  if (!up) throw new Error('chrome 未就绪');
  for (let i = 0; i < 50; i++) {
    try {
      const l = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
      if (l.some(t => t.type === 'page')) break;
    } catch {}
    await sleep(200);
  }
  return { proc, dir };
}

async function connect(port) {
  const list = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
  const page = list.find(t => t.type === 'page');
  if (!page) throw new Error('no page target');
  const ws = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((res, rej) => {
    ws.addEventListener('open', res, { once: true });
    ws.addEventListener('error', rej, { once: true });
  });
  let id = 0;
  const pending = new Map();
  const listeners = new Map();
  ws.addEventListener('message', ev => {
    const m = JSON.parse(ev.data);
    if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
    else if (m.method && listeners.has(m.method)) for (const fn of listeners.get(m.method)) fn(m.params);
  });
  const send = (method, params = {}) => new Promise((res, rej) => {
    const i = ++id;
    const t = setTimeout(() => { pending.delete(i); rej(new Error(method + ' 超时')); }, 30000);
    pending.set(i, m => { clearTimeout(t); m.error ? rej(new Error(method + ': ' + m.error.message)) : res(m.result); });
    ws.send(JSON.stringify({ id: i, method, params }));
  });
  const on = (method, fn) => {
    if (!listeners.has(method)) listeners.set(method, []);
    listeners.get(method).push(fn);
  };
  const waitEvent = (method, timeout = 30000) => new Promise((res, rej) => {
    const t = setTimeout(() => rej(new Error('等待事件超时: ' + method)), timeout);
    const fn = p => { clearTimeout(t); listeners.get(method).splice(listeners.get(method).indexOf(fn), 1); res(p); };
    on(method, fn);
  });
  const evaluate = async (expression) => {
    const r = await send('Runtime.evaluate', { returnByValue: true, awaitPromise: true, expression });
    if (r.exceptionDetails) throw new Error('evaluate 异常: ' + JSON.stringify(r.exceptionDetails.text));
    return r.result.value;
  };
  const navigate = async (url, settle = 600) => {
    const loaded = waitEvent('Page.loadEventFired', 30000).catch(() => null);
    await send('Page.navigate', { url });
    await loaded;
    await sleep(settle);
  };
  const reload = async (ignoreCache = false, settle = 800) => {
    const loaded = waitEvent('Page.loadEventFired', 30000).catch(() => null);
    await send('Page.reload', { ignoreCache });
    await loaded;
    await sleep(settle);
  };
  return { ws, send, on, waitEvent, evaluate, navigate, reload };
}

module.exports = { launch, connect, sleep, CHROME };