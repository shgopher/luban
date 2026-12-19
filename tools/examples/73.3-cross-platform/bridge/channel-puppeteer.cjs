// 与 channel-run.mjs 同一个 channel.html 的另一种跑法：镜像里自带 puppeteer / 没有全局 WebSocket 时用它。
// 用法（zenika/alpine-chrome:with-puppeteer 镜像内）：
//   NODE_PATH=/usr/src/app/node_modules T73_CHROME=/usr/bin/chromium-browser \
//     node bridge/channel-puppeteer.cjs
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require('puppeteer');

const here = __dirname;
const CHROME = process.env.T73_CHROME || '/usr/bin/chromium-browser';
const HTTP_PORT = Number(process.env.T73_HTTP || 18650 + Math.floor(Math.random() * 200));

(async () => {
  const srv = http.createServer((req, res) => {
    const p = path.join(here, decodeURIComponent(req.url.split('?')[0]));
    fs.readFile(p, (err, buf) => {
      if (err) { res.writeHead(404); return res.end('not found'); }
      res.writeHead(200, { 'Content-Type': p.endsWith('.html') ? 'text/html; charset=utf-8' : 'application/octet-stream' });
      res.end(buf);
    });
  });
  await new Promise((r) => srv.listen(HTTP_PORT, '127.0.0.1', r));

  const browser = await puppeteer.launch({
    executablePath: CHROME,
    headless: 'new',
    args: ['--no-sandbox', '--disable-setuid-sandbox', '--disable-dev-shm-usage', '--disable-gpu'],
  });
  try {
    const page = await browser.newPage();
    await page.goto(`http://127.0.0.1:${HTTP_PORT}/channel.html`, { waitUntil: 'load', timeout: 60000 });
    await page.waitForFunction('window.__result !== undefined', { timeout: 180000 });
    const result = await page.evaluate(() => window.__result);
    console.log(JSON.stringify(result, null, 2));
  } finally {
    await browser.close();
    srv.close();
  }
})().catch((e) => { console.error('ERR', e && e.stack || e); process.exit(1); });