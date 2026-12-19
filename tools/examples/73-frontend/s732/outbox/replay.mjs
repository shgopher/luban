// 重放取批：一次只取「每个聚合最早的那条 pending」，最多 50 条（同一聚合的后继等前一条 sent 后才轮到）
// 运行：node replay.mjs [db 路径，默认 /tmp/luban-732/outbox.db]
import { DatabaseSync } from 'node:sqlite';

const DB = process.argv[2] || '/tmp/luban-732/outbox.db';
const db = new DatabaseSync(DB, { readOnly: true });

const pendingTotal = db.prepare("SELECT COUNT(*) c FROM outbox WHERE status='pending'").get().c;

// 聚合队头：同聚合里没有更早的 pending
const q = db.prepare(`
  SELECT o.seq, o.event_id, o.agg_id
  FROM outbox o
  WHERE o.status = 'pending'
    AND NOT EXISTS (
      SELECT 1 FROM outbox p
      WHERE p.agg_id = o.agg_id AND p.status = 'pending' AND p.seq < o.seq
    )
  ORDER BY o.seq
  LIMIT 50
`);
const t0 = performance.now();
const rows = q.all();
const ms = Number((performance.now() - t0).toFixed(2));
const aggCount = db.prepare("SELECT COUNT(DISTINCT agg_id) c FROM outbox WHERE status='pending'").get().c;

console.log(JSON.stringify({
  phase: 'replay-heads',
  pendingTotal,
  pendingAggs: aggCount,
  eligibleHeads: rows.length,
  queryMs: ms,
  first: rows.slice(0, 3),
  note: '8000 条 pending 分布在 200 个聚合（agg-0..agg-199），每聚合最多取 1 条当队头，所以 50 条一批里全是不同聚合',
}, null, 1));