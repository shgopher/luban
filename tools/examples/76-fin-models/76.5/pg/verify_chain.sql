\echo '== 逐条校验：prev_ok 看前序哈希是否接上，hash_ok 看本条内容是否被改 =='
WITH chain AS (
  SELECT seq, prev_hash, hash, actor, action, detail,
         COALESCE(lag(hash) OVER (ORDER BY seq), repeat('0', 64)) AS want_prev
  FROM audit_log
), chk AS (
  SELECT seq,
         prev_hash = want_prev AS prev_ok,
         hash = encode(sha256(convert_to(
           want_prev || '|' || actor || '|' || action || '|' || detail, 'UTF8')), 'hex') AS hash_ok
  FROM chain
)
SELECT seq, prev_ok, hash_ok FROM chk ORDER BY seq;

\echo '== 汇总：chain_ok 为 true 才算整链通过 =='
WITH chain AS (
  SELECT seq, prev_hash, hash, actor, action, detail,
         COALESCE(lag(hash) OVER (ORDER BY seq), repeat('0', 64)) AS want_prev
  FROM audit_log
), chk AS (
  SELECT seq,
         prev_hash = want_prev AS prev_ok,
         hash = encode(sha256(convert_to(
           want_prev || '|' || actor || '|' || action || '|' || detail, 'UTF8')), 'hex') AS hash_ok
  FROM chain
)
SELECT bool_and(prev_ok AND hash_ok) AS chain_ok,
       count(*) FILTER (WHERE NOT (prev_ok AND hash_ok)) AS broken_rows,
       (SELECT hash FROM audit_log ORDER BY seq DESC LIMIT 1) AS tail_hash
FROM chk;