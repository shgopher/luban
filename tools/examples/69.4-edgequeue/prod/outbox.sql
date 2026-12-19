-- 69.4 生产版：SQLite WAL 模式下的本地发件箱（outbox）与独立 ack 水位
-- 用法：sqlite3 /tmp/edge.db < prod/outbox.sql
PRAGMA journal_mode=WAL;
PRAGMA synchronous=FULL;          -- WAL 下默认就是 2(FULL)，这里显式钉死
CREATE TABLE outbox(
  device_id TEXT NOT NULL,
  seq       INTEGER NOT NULL,
  topic     TEXT NOT NULL,
  payload   BLOB NOT NULL,
  ts        INTEGER NOT NULL,
  PRIMARY KEY (device_id, seq)    -- 幂等键：同设备同序号只能有一行
);
CREATE TABLE outbox_ack(          -- 独立水位：ack 只推进这张表，不删 outbox
  device_id TEXT PRIMARY KEY,
  seq       INTEGER NOT NULL
);
INSERT INTO outbox(device_id,seq,topic,payload,ts)
  VALUES ('gw-1001',1001,'dev/1/temp',x'7b2274223a32332e357d',1700000000000);
INSERT INTO outbox_ack(device_id,seq) VALUES ('gw-1001',1000);
