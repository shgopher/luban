// 73.6 生产版验收门禁：Playwright 1.49.1 + axe-core 4.10.2。
// 跑法（在 production/ 下）：npm i
//   node gate.mjs fixed.html                       # 严格模式：任一项不过退出码 1
//   node gate.mjs slop.html                        # 对照组，应被拦截
//   GATE_MODE=warn node gate.mjs slop.html         # 只报告不拦截（上线前演练 / 回滚开关）
import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright';

const require = createRequire(import.meta.url);
const axeSource = require('axe-core').source;
const axeVersion = require('axe-core/package.json').version;
const pwVersion = require('playwright/package.json').version;
const here = path.dirname(fileURLToPath(import.meta.url));
const siteDir = path.resolve(here, '../site');
const pages = process.argv.slice(2);
const mode = process.env.GATE_MODE || 'strict';
if (!pages.length) { console.error('用法: node gate.mjs <页面文件名> [...]'); process.exit(2); }

const types = { '.html': 'text/html; charset=utf-8', '.css': 'text/css', '.js': 'application/javascript', '.svg': 'image/svg+xml' };
const server = http.createServer((req, res) => {
  const file = path.join(siteDir, path.basename(decodeURIComponent(req.url.split('?')[0])));
  fs.readFile(file, (err, buf) => {
    if (err) { res.writeHead(404); res.end('not found'); return; }
    res.writeHead(200, { 'content-type': types[path.extname(file)] || 'application/octet-stream' });
    res.end(buf);
  });
});
await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
const base = `http://127.0.0.1:${server.address().port}`;

const ms = (v) => {
  const first = String(v).split(',')[0].trim();
  return first.endsWith('ms') ? parseFloat(first) : parseFloat(first) * 1000;
};

async function runAxe(page) {
  await page.addScriptTag({ content: axeSource });
  return page.evaluate(async () => {
    const r = await window.axe.run(document, { resultTypes: ['violations'] });
    return r.violations.map((v) => ({ id: v.id, nodes: v.nodes.length }));
  });
}

async function audit(page, url) {
  await page.goto(url, { waitUntil: 'load' });
  const axeInitial = await runAxe(page);
  await page.locator('#open').focus();
  await page.keyboard.press('Enter');
  await page.waitForTimeout(100);
  const visible = () => page.evaluate(() => {
    const m = document.querySelector('#modal');
    return Boolean(m) && !m.hidden && getComputedStyle(m).display !== 'none';
  });
  const opened = await visible();
  const axeOpen = await runAxe(page);
  const focusInDialog = await page.evaluate(() => Boolean(document.activeElement?.closest('#modal')));
  let trapped = opened;
  for (let i = 0; i < 6; i++) {
    await page.keyboard.press('Tab');
    const inside = await page.evaluate(() => Boolean(document.activeElement?.closest('#modal')));
    if (!inside) trapped = false;
  }
  await page.keyboard.press('Escape');
  await page.waitForTimeout(100);
  const escClosed = !(await visible());
  const focusReturned = await page.evaluate(() => document.activeElement?.id === 'open');
  const box = await page.locator('#open').boundingBox();
  await page.setViewportSize({ width: 640, height: 900 });
  const reflow = await page.evaluate(() => ({ scrollWidth: document.documentElement.scrollWidth, innerWidth: window.innerWidth }));
  return { axeInitial, axeOpen, box, opened, focusInDialog, trapped, escClosed, focusReturned, reflow };
}

const browser = await chromium.launch({ args: ['--no-sandbox'] });
console.log(`环境: Node ${process.version} · Playwright ${pwVersion} · Chromium ${browser.version()} · axe-core ${axeVersion}`);
console.log(`门禁模式: ${mode}`);
let anyFail = false;

for (const name of pages) {
  const url = `${base}/${name}`;
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 } });
  const page = await ctx.newPage();
  const a = await audit(page, url);
  const rmCtx = await browser.newContext({ viewport: { width: 1280, height: 800 }, reducedMotion: 'reduce' });
  const rmPage = await rmCtx.newPage();
  await rmPage.goto(url, { waitUntil: 'load' });
  const motion = await rmPage.evaluate(() => {
    const hero = getComputedStyle(document.querySelector('.hero'));
    const btn = getComputedStyle(document.querySelector('.btn'));
    return { animation: hero.animationDuration, transition: btn.transitionDuration };
  });
  const animMs = ms(motion.animation);
  const transMs = ms(motion.transition);

  const axeAll = [...a.axeInitial, ...a.axeOpen];
  const axeZero = axeAll.length === 0;
  const touchOk = a.box && a.box.height >= 44;
  const keyOk = a.opened && a.focusInDialog && a.trapped && a.escClosed && a.focusReturned;
  const motionOk = animMs <= 1 && transMs <= 1;
  const reflowOk = a.reflow.scrollWidth <= a.reflow.innerWidth;
  const checks = { axe: axeZero, touch: touchOk, keyboard: keyOk, motion: motionOk, reflow: reflowOk };
  const failed = Object.entries(checks).filter(([, ok]) => !ok).map(([k]) => k);
  if (failed.length) anyFail = true;

  const fmt = (list) => list.length ? `FAIL ${list.length} 条 [${list.map((v) => `${v.id}×${v.nodes}`).join(', ')}]` : 'PASS 0 条';
  console.log(`\n=== 验收: ${name} ===`);
  console.log(`axe(初始): ${fmt(a.axeInitial)}`);
  console.log(`axe(弹层打开): ${fmt(a.axeOpen)}`);
  console.log(`触控目标: ${touchOk ? 'PASS' : 'FAIL'} #open 高度 ${a.box ? Math.round(a.box.height) : 'n/a'}px（要求 ≥44）`);
  console.log(`键盘弹层: ${keyOk ? 'PASS' : 'FAIL'} opened=${a.opened ? 'yes' : 'no'} focus_in_dialog=${a.focusInDialog ? 'yes' : 'no'} trapped=${a.trapped ? 'yes' : 'no'} esc_closed=${a.escClosed ? 'yes' : 'no'} focus_returned=${a.focusReturned ? 'yes' : 'no'}`);
  console.log(`reduced-motion: ${motionOk ? 'PASS' : 'FAIL'} animation=${animMs}ms transition=${transMs}ms`);
  console.log(`reflow@640: ${reflowOk ? 'PASS' : 'FAIL'} scrollWidth=${a.reflow.scrollWidth} innerWidth=${a.reflow.innerWidth}`);
  console.log(`结论: ${failed.length ? `FAIL（${failed.join(' / ')} 不过）` : 'PASS（5 组检查全部通过）'}`);
  await ctx.close();
  await rmCtx.close();
}

await browser.close();
server.close();
if (mode === 'warn') {
  console.log('\n门禁模式 warn：只报告不拦截，退出码 0（演练 / 回滚用）');
  process.exit(0);
}
process.exit(anyFail ? 1 : 0);