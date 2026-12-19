// 量「入口响应头不同 → 改完服务端入口后，用户第二次导航看到什么」
// 前置：nginx 用 nginx-cachetest.conf（18711 入口 no-store，18712 入口 max-age=300）
// 运行（容器内）：node tests/cache-test.js
const fs = require('node:fs');
const path = require('node:path');
const { launch, connect, sleep } = require('./cdp');

const ROOT = process.env.S735_ROOT || path.resolve(__dirname, '..');
const SITE = process.env.S735_SITE || path.join(ROOT, 'www');
const LOG = path.join(ROOT, 'nginx-logs/access-cachetest.log');
const V1 = path.join(ROOT, 'site/v1/index.html');
const V2 = path.join(ROOT, 'site/v2/index.html');

const setEntry = v => {
  const dst = path.join(SITE, 'index.html');
  fs.copyFileSync(v === 1 ? V1 : V2, dst);
  fs.chmodSync(dst, 0o644);   // nginx worker 用户要能读
};
// 只数入口 `/` 的回源次数（日志格式：server_port status request_uri body_bytes）
const hits = port => (fs.existsSync(LOG) ? fs.readFileSync(LOG, 'utf8').split('\n') : [])
  .filter(l => l.startsWith(port + ' ') && l.split(' ')[2] === '/').length;

(async () => {
  const { proc, dir } = await launch(9455);
  const { ws, send, evaluate, navigate, reload } = await connect(9455);
  await send('Page.enable'); await send('Runtime.enable'); await send('Network.enable');

  const navInfo = () => evaluate(`(() => { const n = performance.getEntriesByType('navigation')[0];
    return { transferSize: n.transferSize, deliveryType: n.deliveryType, decodedBodySize: n.decodedBodySize, build: window.__BUILD__ }; })()`);
  const line = (tag, o, h) => console.log(`${tag}: BUILD=${o.build} transferSize=${o.transferSize} deliveryType=${JSON.stringify(o.deliveryType)} 回源=${h}`);

  for (const [label, port] of [['no-store', 18711], ['max-age=300', 18712]]) {
    setEntry(1);
    await send('Network.clearBrowserCache');
    await navigate('about:blank');
    let h0 = hits(port);
    await navigate(`http://127.0.0.1:${port}/`);
    line(`[${label}] 首次导航`, await navInfo(), hits(port) - h0);

    setEntry(2);                                    // 服务端把入口从 BUILD=1 换成 BUILD=2
    await navigate('about:blank');
    h0 = hits(port);
    await navigate(`http://127.0.0.1:${port}/`);
    line(`[${label}] 改完入口第二次导航`, await navInfo(), hits(port) - h0);

    setEntry(1);                                    // 回滚：入口切回旧版
    await navigate('about:blank');
    h0 = hits(port);
    await navigate(`http://127.0.0.1:${port}/`);
    line(`[${label}] 回滚后第二次导航`, await navInfo(), hits(port) - h0);

    setEntry(2);                                    // 普通重载（相当于 F5）
    h0 = hits(port);
    await reload(false, 1000);
    line(`[${label}] 普通重载 Page.reload`, await navInfo(), hits(port) - h0);

    setEntry(1);                                    // 硬刷新（ignoreCache）
    h0 = hits(port);
    await reload(true, 1000);
    line(`[${label}] 硬刷新 ignoreCache:true`, await navInfo(), hits(port) - h0);
  }

  ws.close(); proc.kill('SIGKILL');
  try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5 }); } catch {}
  void sleep;
})().catch(e => { console.error('ERR', e.stack || e.message); process.exit(1); });