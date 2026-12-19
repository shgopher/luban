// 验证「404 也带 immutable → 浏览器把 404 缓存住，补回资源也拿不到」
// 前置：nginx-buggy.conf 在 18703，nginx-good.conf 在 18701
// 运行（容器内）：node tests/negative-cache-test.js
const fs = require('node:fs');
const path = require('node:path');
const { launch, connect, sleep } = require('./cdp');

const ROOT = process.env.S735_ROOT || path.resolve(__dirname, '..');
const SITE = process.env.S735_SITE || path.join(ROOT, 'www');
const MISSING = 'app.00000000.js';

(async () => {
  fs.rmSync(path.join(SITE, 'assets', MISSING), { force: true });
  const { proc, dir } = await launch(9457);
  const { ws, send, on, evaluate, navigate } = await connect(9457);
  await send('Page.enable'); await send('Runtime.enable'); await send('Network.enable');

  let last = null;
  on('Network.responseReceived', p => {
    if (p.response.url.endsWith(MISSING)) {
      last = { status: p.response.status, fromDiskCache: !!p.response.fromDiskCache };
    }
  });

  async function probe(port, label) {
    await send('Network.clearBrowserCache');
    await navigate(`http://127.0.0.1:${port}/`);
    last = null;
    await evaluate(`fetch('/assets/${MISSING}').then(r => r.status)`);
    await sleep(300);
    const first = last ? JSON.stringify(last) : 'no response event';

    // 把资源补回去
    fs.writeFileSync(path.join(SITE, 'assets', MISSING), 'window.__V="restored";');
    fs.chmodSync(path.join(SITE, 'assets', MISSING), 0o644);
    last = null;
    const code = await evaluate(`fetch('/assets/${MISSING}').then(r => r.status)`);
    await sleep(300);
    const second = last ? JSON.stringify(last) : 'no response event';
    console.log(`[${label}] 缺失时: ${first} | 补回后 fetch status=${code} 来源: ${second}`);
    fs.rmSync(path.join(SITE, 'assets', MISSING), { force: true });
  }

  await probe(18703, 'buggy 404+immutable');
  await probe(18701, 'good  404+no-store');

  ws.close(); proc.kill('SIGKILL');
  try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5 }); } catch {}
})().catch(e => { console.error('ERR', e.stack || e.message); process.exit(1); });