// 实验 A（首屏 JS 体积 → 解析执行）与实验 C（6/12 个接口串行 vs 并发）的探针。
// 在带 Chromium 的容器里跑：
//   NODE_PATH=/usr/src/app/node_modules node chrome-bench.cjs js  /tmp/luban-732-site /tmp/luban-732/a-result.json
//   NODE_PATH=/usr/src/app/node_modules node chrome-bench.cjs net /tmp/luban-732-site /tmp/luban-732/c-result.json
const puppeteer = require('puppeteer');
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');

const MODE = process.argv[2] || 'js';
const SITE = process.argv[3] || '/tmp/luban-732-site';
const OUT = process.argv[4] || `/tmp/luban-732/${MODE}-result.json`;

function startServer(root) {
  const types = { '.html': 'text/html; charset=utf-8', '.js': 'application/javascript' };
  const srv = http.createServer((req, res) => {
    const u = new URL(req.url, 'http://x');
    if (u.pathname === '/api/slow') {
      setTimeout(() => {
        res.writeHead(200, { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' });
        res.end(JSON.stringify({ i: Number(u.searchParams.get('i') || 0) }));
      }, 120); // 每个接口 120 ms 服务端耗时
      return;
    }
    const p = path.join(root, decodeURIComponent(u.pathname));
    fs.readFile(p, (err, buf) => {
      if (err) { res.writeHead(404); return res.end('not found'); }
      res.writeHead(200, { 'Content-Type': types[path.extname(p)] || 'application/octet-stream', 'Cache-Control': 'no-store' });
      res.end(buf);
    });
  });
  return new Promise((r) => srv.listen(0, '127.0.0.1', () => r(srv)));
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const os = require('node:os');
const median = (a) => { const s = [...a].sort((x, y) => x - y); return s[Math.floor(s.length / 2)]; };

async function measureOnce(page, client, url, { latency = 0, mbps = 0, cpu = 1 }) {
  await client.send('Network.setCacheDisabled', { cacheDisabled: true });
  if (mbps > 0) {
    await client.send('Network.emulateNetworkConditions', {
      offline: false, latency, downloadThroughput: Math.round(mbps * 1024 * 1024 / 8),
      uploadThroughput: Math.round(mbps * 0.4 * 1024 * 1024 / 8), connectionType: 'cellular4g',
    });
  } else {
    await client.send('Network.emulateNetworkConditions', {
      offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: -1, connectionType: 'wifi',
    });
  }
  await client.send('Emulation.setCPUThrottlingRate', { rate: cpu });
  await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 300000 });
  await page.waitForFunction(() => performance.getEntriesByName('content-ready').length > 0, { timeout: 300000, polling: 50 });
  await sleep(150);
  return page.evaluate(() => {
    const nav = performance.getEntriesByType('navigation')[0] || {};
    const res = performance.getEntriesByType('resource');
    const sum = (a, k) => a.reduce((s, x) => s + (x[k] || 0), 0);
    const js = res.find((x) => x.name.endsWith('.js'));
    const ready = performance.getEntriesByName('content-ready')[0];
    const jsStart = performance.getEntriesByName('js-start')[0];
    return {
      ttfb: Math.round(nav.responseStart || 0),
      load: Math.round(nav.loadEventEnd || 0),
      jsRespEnd: js ? Math.round(js.responseEnd) : 0,
      jsStart: jsStart ? Math.round(jsStart.startTime) : 0,
      ready: ready ? Math.round(ready.startTime) : null,
      longtaskMs: Math.round(sum(performance.getEntriesByType('longtask'), 'duration')),
      longtaskN: performance.getEntriesByType('longtask').length,
      res: res.length,
      wireBytes: sum(res, 'transferSize') + (nav.transferSize || 0),
      decodedBytes: sum(res, 'decodedBodySize') + (nav.decodedBodySize || 0),
    };
  });
}

// 共享主机上别的容器会抢 CPU：每轮取中位数，同时保留最小值（min 对偶发抢占更稳）
const minOf = (a) => Math.min(...a);

async function measure(page, client, url, opts, runs) {
  const rows = [];
  for (let i = 0; i <= runs; i++) {
    const r = await measureOnce(page, client, url, opts);
    if (i > 0) rows.push(r);
  }
  const out = {};
  for (const k of Object.keys(rows[0])) out[k] = median(rows.map((r) => r[k] ?? 0));
  out.min = {};
  for (const k of ['ready', 'jsRespEnd', 'jsStart', 'load']) out.min[k] = minOf(rows.map((r) => r[k] ?? 0));
  out.runs = runs;
  return out;
}

(async () => {
  const srv = await startServer(SITE);
  const port = srv.address().port;
  const base = `http://127.0.0.1:${port}`;
  const browser = await puppeteer.launch({
    executablePath: process.env.CHROME_PATH || '/usr/bin/chromium-browser',
    headless: true,
    args: ['--no-sandbox', '--disable-dev-shm-usage', '--disable-gpu', '--disable-background-timer-throttling'],
  });
  const page = await browser.newPage();
  const client = await page.createCDPSession();
  await client.send('Network.enable');
  await client.send('Page.enable');
  const out = {};
  const meta = { loadavgStart: os.loadavg().map((x) => x.toFixed(2)).join(' '), cpuCount: os.cpus().length };
  if (MODE === 'js') {
    for (const name of ['js_0.html', 'js_0_3mb.html', 'js_1mb.html', 'js_3mb.html']) {
      const u = `${base}/${name}`;
      // 机器是共享的 1 vCPU：采样次数加到 5（快网络）/ 4（4G），中位数与最小值都留
      out[`/${name} fast_cpu1`] = await measure(page, client, u, { cpu: 1 }, 5);
      out[`/${name} fast_cpu4`] = await measure(page, client, u, { cpu: 4 }, 5);
      out[`/${name} fast_cpu6`] = await measure(page, client, u, { cpu: 6 }, 5);
      out[`/${name} 4g_cpu4`] = await measure(page, client, u, { latency: 150, mbps: 1.6, cpu: 4 }, 4);
      console.error('done', name);
    }
  } else if (MODE === 'net') {
    for (const name of ['c_serial6.html', 'c_par6.html', 'c_serial12.html', 'c_par12.html']) {
      const u = `${base}/${name}`;
      out[`/${name}`] = await measure(page, client, u, { latency: 150, mbps: 1.6, cpu: 4 }, 5);
      console.error('done', name);
    }
  }
  meta.loadavgEnd = os.loadavg().map((x) => x.toFixed(2)).join(' ');
  fs.mkdirSync(path.dirname(OUT), { recursive: true });
  fs.writeFileSync(OUT, JSON.stringify({ meta, ...out }, null, 1));
  console.log(JSON.stringify(out, null, 1));
  await browser.close();
  srv.close();
})().catch((e) => { console.error('ERR', e.stack || e.message); process.exit(1); });