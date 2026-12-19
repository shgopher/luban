// 原理版：不装 nginx、不开浏览器，把「一次前端发布」压成一个状态机
// 运行：node switch.js
const crypto = require('node:crypto');

const hash = s => crypto.createHash('sha256').update(s).digest('hex').slice(0, 8);
const assetUrl = body => `/assets/app.${hash(body)}.js`;   // 内容变则 URL 变

const server = { assets: new Set(), entry: '' };           // 现存资源 + 当前入口

function publish(version, drop = []) {
  const url = assetUrl(`window.__V="${version}"`);
  server.assets.add(url);                                  // ① 先传资源：新 URL，旧入口还没指向它
  server.entry = `<script src="${url}"></script>`;         // ② 再切入口：一次赋值 = 原子切换
  for (const u of drop) server.assets.delete(u);           // ③ 可选：删旧资源（下面演示代价）
  return url;
}

function get(path) {
  if (path === '/') return server.entry ? 200 : 404;       // 页面：读入口
  return server.assets.has(path) ? 200 : 404;              // 资源：按 URL 精确命中
}

const v1 = publish('v1');
console.log('① 发布 v1 → 入口指向', v1);
const v2 = publish('v2');
console.log('② 发布 v2 → 入口指向', v2, '；新访客 GET / =', get('/'));
console.log('③ 旧标签页 GET', v1, '=', get(v1));
publish('v3', [v1]);
console.log('④ 删掉 v1 资源后，旧标签页 GET', v1, '=', get(v1));