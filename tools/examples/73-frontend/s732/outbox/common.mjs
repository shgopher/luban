// 73.2 生产版共享：SQLite outbox 的 schema 与开关配置（Node 24 内置 node:sqlite，零依赖）
import { DatabaseSync } from 'node:sqlite';
import { createHash } from 'node:crypto';
import fs from 'node:fs';

export const SCHEMA_V1 = `
CREATE TABLE IF NOT EXISTS outbox (
  seq          INTEGER PRIMARY KEY AUTOINCREMENT,
  event_id     TEXT NOT NULL UNIQUE,
  agg_id       TEXT NOT NULL,
  kind         TEXT NOT NULL,
  status       TEXT NOT NULL DEFAULT 'pending',
  base_version INTEGER NOT NULL DEFAULT 0,
  payload      TEXT NOT NULL,
  created_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS ix_outbox_status_seq ON outbox(status, seq);
CREATE INDEX IF NOT EXISTS ix_outbox_agg_seq ON outbox(agg_id, seq);
`;

// 幂等键 = device_id + 序号 + 短哈希（真实实现用 ULID，这里只用标准库复现「全局唯一」）
export const eventId = (i) =>
  `evt-${i}-${createHash('sha1').update(`dev1:${i}`).digest('hex').slice(0, 8)}`;

// 每条事件约 190 B 的网络载荷，让 WAL 体积接近真实
export const payload = (i) =>
  JSON.stringify({ user_id: `u_${String(i % 5000).padStart(5, '0')}`, target: `post-${i % 97}`, action: 'like', client_ts: 1766000000000 + i, device: 'iPhone15,2', app_version: '2.5.0', page: 'feed', idem: 'same-key-on-retry' });

export function openDb(file, { create = true } = {}) {
  if (create) for (const p of [file, `${file}-wal`, `${file}-shm`]) fs.rmSync(p, { force: true });
  const db = new DatabaseSync(file);
  db.exec('PRAGMA journal_mode=WAL;PRAGMA synchronous=NORMAL;');
  return db;
}

export function loadConfig(file) {
  return JSON.parse(fs.readFileSync(file, 'utf8'));
}