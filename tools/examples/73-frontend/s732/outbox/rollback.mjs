// 可退：outbox.enabled=false 退回直连请求；min_supported 回退一版放行旧客户端
// 运行：node rollback.mjs
import { DatabaseSync } from 'node:sqlite';
import http from 'node:http';
import fs from 'node:fs';
import { openDb, SCHEMA_V1, eventId, payload } from './common.mjs';

const CFG = '/tmp/luban-732/config.json';
const DB = '/tmp/luban-732/rollback.db';
let directHits = 0;
const srv = http.createServer((req, res) => {
  if (req.url === '/events') {
    directHits++;
    setTimeout(() => { res.writeHead(200); res.end('ok'); }, 1500); // 弱网：1.5 s 才回来
    return;
  }
  res.writeHead(404); res.end();
});
await new Promise((r) => srv.listen(17393, '127.0.0.1', r));

const db = openDb(DB);
db.exec(SCHEMA_V1);
const put = db.prepare('INSERT OR IGNORE INTO outbox(event_id, agg_id, kind, status, base_version, payload, created_at) VALUES (?,?,?,?,0,?,?)');

async function accept(cfg, i) {
  if (cfg.outbox_enabled) {
    put.run(eventId(i), 'agg-1', 'like', 'pending', payload(i), Date.now());
    return 'queued（写本地队列，UI 立即成功）';
  }
  try {
    const ac = new AbortController();
    setTimeout(() => ac.abort(), 500);
    const r = await fetch('http://127.0.0.1:17393/events', { method: 'POST', body: '{}', signal: ac.signal });
    return `direct 200（${r.status}）`;
  } catch (e) {
    return `direct failed: ${e.name}（500 ms 超时，操作丢了）`;
  }
}

// 版本闸门：客户端 v < min_supported 返回 426 强制升级
const vCompare = (a, b) => a.split('.').map(Number).reduce((acc, n, i) => acc || (n - Number(b.split('.')[i])), 0);

const cfgOn = { outbox_enabled: true, rollout_percent: 100, min_supported: '2.3.0', latest: '2.5.0' };
const cfgOff = { ...cfgOn, outbox_enabled: false };
fs.writeFileSync(CFG, JSON.stringify(cfgOn));
const onResult = await accept(cfgOn, 1);
fs.writeFileSync(CFG, JSON.stringify(cfgOff));
const offResult = await accept(cfgOff, 2);
const queuedCount = db.prepare('SELECT COUNT(*) c FROM outbox').get().c;
const c = (v, cfg) => { const cmp = vCompare(v, cfg.min_supported); return cmp < 0 ? `426 强制升级（min_supported=${cfg.min_supported}）` : `200 放行（v=${v} >= ${cfg.min_supported}）`; };
const oldPolicy = { min_supported: '2.4.0' }, rolledBack = { min_supported: '2.3.0' };
console.log(JSON.stringify({
  switch: { outbox_enabled_true: onResult, after_set_false: offResult, queuedCountAfterBoth: queuedCount, directRequestsSeenByServer: directHits },
  version_gate: {
    client_v2_3_0_under_2_4_0: c('2.3.0', oldPolicy),
    after_rollback_min_supported_2_3_0: c('2.3.0', rolledBack),
  },
}, null, 1));
srv.close(); db.close();