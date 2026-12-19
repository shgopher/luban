// 实测 B：outbox 的写入 / 去重 / 重放扫描 / 批量提交 vs 每条提交（5 轮取中位数）
// 运行：node bench.mjs [输出目录，默认 /tmp/luban-732]
import { openDb, SCHEMA_V1, eventId, payload } from './common.mjs';
import { performance } from 'node:perf_hooks';
import fs from 'node:fs';
import os from 'node:os';

const DIR = process.argv[2] || '/tmp/luban-732';
const ROWS = 10000, DUP = 1000, BATCH = 50, SINGLE = 1000, ROUNDS = 5;

function runOnce(k) {
  const DB = k === ROUNDS - 1 ? `${DIR}/outbox.db` : `${DIR}/outbox-${k}.db`;
  const db = openDb(DB);
  db.exec(SCHEMA_V1);
  db.exec('PRAGMA user_version=1;');
  const ins = db.prepare(
    'INSERT INTO outbox(event_id, agg_id, kind, status, base_version, payload, created_at) VALUES (?,?,?,?,0,?,?)'
  );
  const t0 = performance.now();
  db.exec('BEGIN');
  for (let i = 0; i < ROWS; i++) {
    ins.run(eventId(i), `agg-${i % 200}`, i % 3 === 0 ? 'comment' : 'like',
      i < 2000 ? 'sent' : 'pending', payload(i), 1766000000000 + i);
  }
  db.exec('COMMIT');
  const writeMs = performance.now() - t0;

  const dup = db.prepare(
    'INSERT OR IGNORE INTO outbox(event_id, agg_id, kind, status, base_version, payload, created_at) VALUES (?,?,?,?,0,?,?)'
  );
  const t1 = performance.now();
  let dupRejected = 0;
  for (let i = 5000; i < 5000 + DUP; i++) {
    const r = dup.run(eventId(i), 'agg-dup', 'like', 'pending', 'x', 0);
    if (Number(r.changes) === 0) dupRejected++;
  }
  const dupMs = performance.now() - t1;

  const t2 = performance.now();
  const pending = db.prepare("SELECT seq, event_id, agg_id, payload FROM outbox WHERE status='pending' ORDER BY seq").all();
  const scanMs = performance.now() - t2;

  const t3 = performance.now();
  db.prepare("SELECT seq, event_id FROM outbox WHERE status='pending' ORDER BY seq LIMIT 500").all();
  const limit500Ms = performance.now() - t3;

  const one = db.prepare('SELECT seq, status FROM outbox WHERE event_id=?');
  const t4 = performance.now();
  for (let i = 3000; i < 4000; i++) one.get(eventId(i));
  const get1000Ms = performance.now() - t4;

  const t5 = performance.now();
  const memArray = [];
  for (let i = 0; i < ROWS; i++) memArray.push({ seq: i + 1, event_id: eventId(i), status: i < 2000 ? 'sent' : 'pending' });
  const memBuildMs = performance.now() - t5;
  if (k === 0) fs.writeFileSync(`${DIR}/mem-array.json`, JSON.stringify({ pid: process.pid, count: memArray.length, note: '内存数组，只在本进程存活' }));

  // 对照 1：每 50 条提交一次（队列推荐的攒批粒度）
  const dbB = openDb(`${DIR}/batch50-${k}.db`);
  dbB.exec(SCHEMA_V1);
  const insB = dbB.prepare('INSERT INTO outbox(event_id, agg_id, kind, status, base_version, payload, created_at) VALUES (?,?,?,?,0,?,?)');
  const t6 = performance.now();
  for (let b = 0; b < ROWS; b += BATCH) {
    dbB.exec('BEGIN');
    for (let i = b; i < b + BATCH; i++) insB.run(eventId(i), `agg-${i % 200}`, 'like', 'pending', payload(i), 1766000000000 + i);
    dbB.exec('COMMIT');
  }
  const batch50Ms = performance.now() - t6;

  // 对照 2：每条一次隐式事务（移动端最常见的写法）
  const dbC = openDb(`${DIR}/single-${k}.db`);
  dbC.exec(SCHEMA_V1);
  const insC = dbC.prepare('INSERT INTO outbox(event_id, agg_id, kind, status, base_version, payload, created_at) VALUES (?,?,?,?,0,?,?)');
  const t7 = performance.now();
  for (let i = 0; i < SINGLE; i++) insC.run(eventId(i), `agg-${i % 20}`, 'like', 'pending', payload(i), 1766000000000 + i);
  const singleMs = performance.now() - t7;

  const stat = (p) => (fs.existsSync(p) ? fs.statSync(p).size : 0);
  const sqliteVersion = db.prepare('SELECT sqlite_version() v').get().v;
  const journal = db.prepare('PRAGMA journal_mode').get().journal_mode;
  const sync = db.prepare('PRAGMA synchronous').get().synchronous;
  const out = {
    env: {
      node: process.version,
      sqlite: `node:sqlite DatabaseSync / SQLite ${sqliteVersion}`,
      platform: `${process.platform} ${process.arch}`,
      cpu: os.cpus()[0]?.model || 'unknown',
      cores: os.cpus().length,
      loadavg: (() => { try { return fs.readFileSync('/proc/loadavg', 'utf8').trim().split(' ').slice(0, 3).join(' '); } catch { return 'n/a'; } })(),
      journal_mode: journal,
      synchronous: sync,
    },
    rows: ROWS,
    writeMs: +writeMs.toFixed(1),
    writePerRowUs: +((writeMs * 1000) / ROWS).toFixed(2),
    dupCheck1000Ms: +dupMs.toFixed(1),
    dupRejected,
    fullScanPendingMs: +scanMs.toFixed(1),
    fullScanRows: pending.length,
    scanLimit500Ms: +limit500Ms.toFixed(2),
    getByEventId1000Ms: +get1000Ms.toFixed(1),
    getByEventIdUs: +((get1000Ms * 1000) / 1000).toFixed(1),
    dbBytes: stat(DB),
    walBytes: stat(`${DB}-wal`),
    payloadBytes: payload(0).length,
    memArrayBuildMs: +memBuildMs.toFixed(2),
    batch50: { rows: ROWS, batch: BATCH, batches: ROWS / BATCH, totalMs: +batch50Ms.toFixed(1), perRowUs: +((batch50Ms * 1000) / ROWS).toFixed(2) },
    singleCommit: { rows: SINGLE, totalMs: +singleMs.toFixed(1), perRowUs: +((singleMs * 1000) / SINGLE).toFixed(1) },
  };
  db.close(); dbB.close(); dbC.close();
  for (const p of [`${DIR}/batch50-${k}.db`, `${DIR}/single-${k}.db`]) fs.rmSync(p, { force: true });
  if (k !== ROUNDS - 1) fs.rmSync(DB, { force: true });
  return out;
}

for (const p of [`${DIR}/outbox.db`, `${DIR}/outbox.db-wal`, `${DIR}/outbox.db-shm`]) fs.rmSync(p, { force: true });
const runs = [];
for (let k = 0; k < ROUNDS; k++) runs.push(runOnce(k));
const med = (a) => { const s = [...a].sort((x, y) => x - y); return s[Math.floor(s.length / 2)]; };
const base = runs[0];
const summary = {
  env: base.env,
  rounds: ROUNDS,
  rows: ROWS,
  writeMs: med(runs.map(r => r.writeMs)),
  writePerRowUs: med(runs.map(r => r.writePerRowUs)),
  dupCheck1000Ms: med(runs.map(r => r.dupCheck1000Ms)),
  dupRejected: 1000,
  fullScanPendingMs: med(runs.map(r => r.fullScanPendingMs)),
  fullScanRows: base.fullScanRows,
  scanLimit500Ms: med(runs.map(r => r.scanLimit500Ms)),
  getByEventId1000Ms: med(runs.map(r => r.getByEventId1000Ms)),
  getByEventIdUs: med(runs.map(r => r.getByEventIdUs)),
  dbBytes: base.dbBytes,
  walBytes: base.walBytes,
  payloadBytes: base.payloadBytes,
  memArrayBuildMs: med(runs.map(r => r.memArrayBuildMs)),
  batch50: { rows: ROWS, batch: BATCH, batches: ROWS / BATCH, totalMs: med(runs.map(r => r.batch50.totalMs)), perRowUs: med(runs.map(r => r.batch50.perRowUs)) },
  singleCommit: { rows: SINGLE, totalMs: med(runs.map(r => r.singleCommit.totalMs)), perRowUs: med(runs.map(r => r.singleCommit.perRowUs)) },
  allRounds: runs.map(r => ({ writeMs: r.writeMs, dupCheck1000Ms: r.dupCheck1000Ms, fullScanPendingMs: r.fullScanPendingMs, batch50PerRowUs: r.batch50.perRowUs, singleCommitPerRowUs: r.singleCommit.perRowUs })),
};
console.log(JSON.stringify(summary, null, 1));