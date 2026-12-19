// 失败路径：老版本库（user_version=1 没有 base_version 列）直接跑新版本查询会报错；迁移后才能用
// 运行：node migrate.mjs [db 路径，默认 /tmp/luban-732/migrate.db]
import { openDb, SCHEMA_V1 } from './common.mjs';
import fs from 'node:fs';

const DB = process.argv[2] || '/tmp/luban-732/migrate.db';
fs.rmSync(`${DB}-wal`, { force: true });
const db = openDb(DB);
db.exec(SCHEMA_V1.replace(/base_version[^,]*,/, ''));
db.exec('PRAGMA user_version=1;');
const ins = db.prepare("INSERT INTO outbox(event_id, agg_id, kind, status, payload, created_at) VALUES (?,?,?,?,?,?)");
db.exec('BEGIN');
ins.run('evt-old-1', 'agg-1', 'like', 'pending', 'x', 1);
ins.run('evt-old-2', 'agg-2', 'like', 'pending', 'x', 2);
db.exec('COMMIT');

const verBefore = db.prepare('PRAGMA user_version').get().user_version;
let queryError = null;
try {
  db.prepare('SELECT seq, base_version FROM outbox').all(); // 新版本代码的查询
} catch (e) {
  queryError = e.message;
}

// 迁移：ALTER TABLE + 提升 user_version，放在同一个事务里
db.exec('BEGIN; ALTER TABLE outbox ADD COLUMN base_version INTEGER NOT NULL DEFAULT 0; PRAGMA user_version=2; COMMIT;');
const verAfter = db.prepare('PRAGMA user_version').get().user_version;
const rows = db.prepare('SELECT seq, event_id, base_version FROM outbox ORDER BY seq').all();
db.close();
console.log(JSON.stringify({ userVersionBefore: verBefore, queryOnOldSchemaError: queryError, userVersionAfter: verAfter, rowsAfterMigration: rows }, null, 1));