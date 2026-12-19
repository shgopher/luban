// 重启恢复：新进程只凭磁盘上的 SQLite 文件读回队列（内存数组进程退出即消失）
// 运行：node reopen.mjs [db 路径，默认 /tmp/luban-732/outbox.db]
import { DatabaseSync } from 'node:sqlite';
import fs from 'node:fs';

const DB = process.argv[2] || '/tmp/luban-732/outbox.db';
const db = new DatabaseSync(DB, { readOnly: true });
const byStatus = db.prepare('SELECT status, COUNT(*) c FROM outbox GROUP BY status ORDER BY status').all();
const maxSeq = db.prepare('SELECT MAX(seq) m FROM outbox').get().m;
const firstPending = db.prepare("SELECT seq, event_id, status FROM outbox WHERE status='pending' ORDER BY seq LIMIT 3").all();
const integrity = db.prepare('PRAGMA integrity_check').get().integrity_check;
const total = db.prepare('SELECT COUNT(*) c FROM outbox').get().c;
db.close();

const memFile = '/tmp/luban-732/mem-array.json';
const snapshot = fs.existsSync(memFile);
console.log(JSON.stringify({
  phase: 'restart-read',
  pid: process.pid,
  dbBytes: fs.statSync(DB).size,
  rowsAfterRestart: total,
  byStatus,
  maxSeq,
  firstPending,
  integrityCheck: integrity,
  memArrayFileExists: snapshot,
  memArrayQueryable: false,
}, null, 1));
console.log('mem array in fresh process = undefined（上一进程的 JS 数组不在了；mem-array.json 只是快照文件，不是可查询的队列）');