// 旧标签页 + 已删除的 chunk：404 白屏 → 自动刷新兜底（每会话 1 次）→ 第二次停在空白
// 前置：nginx 用 nginx-good.conf（18701）
// 运行（容器内）：node tests/oldtab-test.js
const fs = require('node:fs');
const path = require('node:path');
const { launch, connect, sleep } = require('./cdp');

const ROOT = process.env.S735_ROOT || path.resolve(__dirname, '..');
const SITE = process.env.S735_SITE || path.join(ROOT, 'www');
const V2 = path.join(ROOT, 'site/v2/index.html');
const V1 = path.join(ROOT, 'site/v1/index.html');
const OLD_CHUNK = 'app.28b390f0.js';

(async () => {
  // 把站点切成「v2 已发布、v1 资源已删」的状态
  fs.copyFileSync(V2, path.join(SITE, 'index.html'));
  fs.rmSync(path.join(SITE, 'assets', OLD_CHUNK), { force: true });
  fs.copyFileSync(V1, path.join(SITE, 'oldtab.html'));
  fs.copyFileSync(path.join(ROOT, 'site/v1/oldtab-recover.html'), path.join(SITE, 'oldtab-recover.html'));
  for (const f of ['index.html', 'oldtab.html', 'oldtab-recover.html']) fs.chmodSync(path.join(SITE, f), 0o644);

  const { proc, dir } = await launch(9456);
  const { ws, send, on, evaluate, navigate } = await connect(9456);
  await send('Page.enable'); await send('Runtime.enable'); await send('Network.enable');

  const net = [];
  on('Network.responseReceived', p => {
    const u = new URL(p.response.url);
    net.push(`${p.response.status} ${u.pathname}${u.search}`);
  });

  // A) 旧页面（旧入口 HTML 仍引用已删除的 v1 chunk）
  net.length = 0;
  await navigate('http://127.0.0.1:18701/oldtab.html', 1000);
  const a = await evaluate(`({ bodyLen: document.body.innerText.length, v: window.__V, build: window.__BUILD__ })`);
  console.log(`A 旧页面请求已删 chunk: bodyTextLen=${a.bodyLen} window.__V=${a.v} __BUILD__=${a.build}`);
  console.log(`  响应: ${net.join(' | ')}`);

  // B) 带自动刷新兜底的旧页面：chunk 404 → 跳到 /?recovered=... → v2 渲染
  net.length = 0;
  await navigate('http://127.0.0.1:18701/oldtab-recover.html', 300);
  await sleep(2500);
  const b = await evaluate(`({ href: location.href, app: document.getElementById('app').textContent, v: window.__V, build: window.__BUILD__, reloads: sessionStorage.getItem('t73_reloads') })`);
  console.log(`B 自动刷新后: url=${b.href.replace(/recovered=\\d+/, 'recovered=<ts>')} #app="${b.app}" __V=${b.v} __BUILD__=${b.build} reloads=${b.reloads}`);
  console.log(`  响应: ${net.join(' | ')}`);

  // C) 同一会话第二次进旧页面：reloads=1，不再刷新，停在空白
  net.length = 0;
  await navigate('http://127.0.0.1:18701/oldtab-recover.html', 300);
  await sleep(2500);
  const c = await evaluate(`({ href: location.href, app: document.getElementById('app').textContent, v: window.__V, reloads: sessionStorage.getItem('t73_reloads') })`);
  console.log(`C 同一会话第二次进旧页面: url=${c.href} #app="${c.app}" __V=${c.v} reloads=${c.reloads}`);
  console.log(`  响应: ${net.join(' | ')}`);

  ws.close(); proc.kill('SIGKILL');
  try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5 }); } catch {}
})().catch(e => { console.error('ERR', e.stack || e.message); process.exit(1); });