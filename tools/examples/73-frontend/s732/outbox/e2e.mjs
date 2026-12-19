// 失败路径：服务端 500 后客户端用同一个幂等键重试；确认包丢了重发也不会重复记账（服务端 UNIQUE 去重）
// 运行：node e2e.mjs
import http from 'node:http';
import { DatabaseSync } from 'node:sqlite';
import fs from 'node:fs';
import { openDb, SCHEMA_V1, eventId, payload } from './common.mjs';

const CLIENT_DB = '/tmp/luban-732/e2e-client.db';
const SERVER_DB = '/tmp/luban-732/e2e-server.db';
for (const p of [CLIENT_DB, SERVER_DB, `${CLIENT_DB}-wal`, `${SERVER_DB}-wal`, `${CLIENT_DB}-shm`, `${SERVER_DB}-shm`]) fs.rmSync(p, { force: true });

// 服务端：applied(event_id PRIMARY KEY) 是唯一约束，重复 key 直接忽略
const sdb = new DatabaseSync(SERVER_DB);
sdb.exec('PRAGMA journal_mode=WAL;CREATE TABLE applied(event_id TEXT PRIMARY KEY, agg_id TEXT NOT NULL);');
const sIns = sdb.prepare('INSERT OR IGNORE INTO applied(event_id, agg_id) VALUES (?,?)');
let attempts = 0, dupCount = 0;
const srv = http.createServer((req, res) => {
  let body = '';
  req.on('data', (c) => (body += c));
  req.on('end', () => {
    const ev = JSON.parse(body);
    attempts++;
    if (ev.event_id === eventId(0) && attempts === 1) { res.writeHead(500); res.end('server error'); return; } // 第一次 500
    const r = sIns.run(ev.event_id, ev.agg_id);
    const dup = Number(r.changes) === 0;
    if (dup) dupCount++;
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ duplicate: dup }));
  });
});
await new Promise((r) => srv.listen(17394, '127.0.0.1', r));

const cdb = openDb(CLIENT_DB);
cdb.exec(SCHEMA_V1);
const put = cdb.prepare('INSERT INTO outbox(event_id, agg_id, kind, status, base_version, payload, created_at) VALUES (?,?,?,?,0,?,?)');
cdb.exec('BEGIN');
for (let i = 0; i < 4; i++) put.run(eventId(i), `post-${7 + (i % 2)}`, 'like', 'pending', payload(i), i);
cdb.exec('COMMIT');

const pendingQ = cdb.prepare("SELECT seq, event_id, agg_id FROM outbox WHERE status='pending' ORDER BY seq");
const markSent = cdb.prepare("UPDATE outbox SET status='sent' WHERE seq=?");
const sendOne = async (row) => {
  const r = await fetch('http://127.0.0.1:17394/events', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ event_id: row.event_id, agg_id: row.agg_id }) });
  return r.status;
};

const rounds = [];
for (let round = 1; round <= 3; round++) {
  const rows = pendingQ.all();
  if (!rows.length) break;
  const log = [];
  for (const row of rows) {
    // 第一轮故意只发前 2 条就退出（放回 pending），留给第二轮重试
    if (round === 1 && log.length === 2) break;
    const status = await sendOne(row);
    if (status === 200) { markSent.run(row.seq); log.push(`seq${row.seq} -> 200 sent`); }
    else log.push(`seq${row.seq} -> ${status} pending（下轮用同一 key 重试）`);
  }
  rounds.push({ round, log });
}

// 最后一击：seq2 的 200 确认包丢了，客户端拿同一 key 重发一次 —— 服务端应当回 duplicate，账不变
const resendStatus = await sendOne({ event_id: eventId(1), agg_id: 'post-8' });
const resendDup = dupCount > 0;

const serverApplied = sdb.prepare('SELECT COUNT(*) c FROM applied').get().c;
const serverByAgg = sdb.prepare('SELECT agg_id, COUNT(*) c FROM applied GROUP BY agg_id ORDER BY agg_id').all();
const clientStatus = cdb.prepare('SELECT status, COUNT(*) c FROM outbox GROUP BY status').all();
console.log(JSON.stringify({ rounds, attempts, resend: { status: resendStatus, duplicate: resendDup }, serverApplied, serverDuplicates: dupCount, serverByAgg, clientStatus }, null, 1));
srv.close(); cdb.close(); sdb.close();