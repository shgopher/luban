CREATE DATABASE IF NOT EXISTS im;
USE im;
DROP TABLE IF EXISTS messages;
CREATE TABLE messages (
  conv_id VARCHAR(32) NOT NULL,
  seq BIGINT NOT NULL,
  msg_id VARCHAR(64) NOT NULL,
  sender VARCHAR(32) NOT NULL,
  body VARCHAR(255) NOT NULL,
  ts_ms BIGINT NOT NULL,
  PRIMARY KEY (conv_id, seq),
  UNIQUE KEY uk_conv_msg (conv_id, msg_id)
) ENGINE=InnoDB PARTITION BY KEY(conv_id) PARTITIONS 4;
INSERT INTO messages VALUES
  ("c1", 41, "m_c1_0041", "u1002", "hello-sync", 1797579071391),
  ("c1", 42, "m_c1_0042", "u1001", "hello-sync-2", 1797579081391),
  ("c2", 41, "m_c2_0041", "u1003", "hi", 1797579091391);
SELECT conv_id, MAX(seq) AS last_seq, COUNT(*) AS total FROM messages GROUP BY conv_id ORDER BY conv_id;
SELECT conv_id, seq, msg_id, body FROM messages WHERE conv_id="c1" ORDER BY seq;
