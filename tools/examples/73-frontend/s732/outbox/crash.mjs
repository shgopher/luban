// 失败路径：进程在事务提交前被杀 —— 未提交的行不落盘（SQLite 的原子性兜底）
// 运行：node crash.mjs [db 路径，默认 /tmp/luban-732/outbox.db]
import { DatabaseSync } from 'node:sqlite';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';

const DB = process.argv[2] || '/tmp/luban-732/outbox.db';
const count = () => {
  const d = new DatabaseSync(DB, { readOnly: true });
  const n = d.prepare('SELECT COUNT(*) c FROM outbox').get().c;
  d.close();
  return n;
};
const before = count();

// 子进程：BEGIN 后写 100 行，不 COMMIT 直接退出（模拟 App 被杀 / 闪退）
if (process.argv[3] === '--child') {
  const db = new DatabaseSync(DB);
  db.exec("PRAGMA journal_mode=WAL;PRAGMA synchronous=NORMAL;BEGIN IMMEDIATE;");
  const ins = db.prepare("INSERT INTO outbox(event_id, agg_id, kind, status, base_version, payload, created_at) VALUES (?,?,?,?,0,'x',0)");
  for (let i = 0; i < 100; i++) ins.run(`crash-${process.pid}-${i}`, 'agg-7', 'like', 'pending');
  process.exit(9); // 不 COMMIT、不 close
}

try {
  execFileSync(process.execPath, [new URL(import.meta.url).pathname, DB, '--child'], { stdio: 'inherit' });
} catch (e) {
  console.log(`child exited with code ${e.status}（未 COMMIT 就退出）`);
}
const after = count();
const db = new DatabaseSync(DB, { readOnly: true });
const integrity = db.prepare('PRAGMA integrity_check').get().integrity_check;
const crashRows = db.prepare("SELECT COUNT(*) c FROM outbox WHERE event_id LIKE 'crash-%'").get().c;
db.close();
console.log(JSON.stringify({ before, after, crashRowsPersisted: crashRows, integrityCheck: integrity, note: '未提交的 100 行没有留下' }, null, 1));