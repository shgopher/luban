-- 迟到批次到达前，先把当前的代理键存一份，用来证明“重建版本链不会换键”。
USE dw;

DROP TABLE IF EXISTS key_snapshot;
CREATE TABLE key_snapshot AS
SELECT product_key, product_id, valid_from FROM dim_product;

SELECT COUNT(*) AS snapshot_keys FROM key_snapshot;
