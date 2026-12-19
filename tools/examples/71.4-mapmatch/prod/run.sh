#!/usr/bin/env bash
# 71.4 增补生产版：PostgreSQL 16.16 实跑地图匹配（跳点剔除 / 逐点最近 / Viterbi / 停留 / 参数回滚）
set -euo pipefail
cd "$(dirname "$0")"
C=luban714-pg
PORT=15418
docker rm -f "$C" >/dev/null 2>&1 || true
docker run -d --name "$C" -p 127.0.0.1:$PORT:5432 \
  -e POSTGRES_PASSWORD=pg -e POSTGRES_DB=luban -e POSTGRES_INITDB_ARGS='--no-locale' \
  postgres:16-alpine >/dev/null
for i in $(seq 1 60); do
  if docker exec "$C" psql -U postgres -d luban -c "select 1" >/dev/null 2>&1; then break; fi
  sleep 0.3
done
PSQL() { docker exec -i "$C" psql -U postgres -d luban -v ON_ERROR_STOP=1 "$@"; }

cat prod.sql | PSQL -q

echo "=== 0) 环境与数据量 ==="
PSQL -tAc "select version()" | cut -c1-60
PSQL -tAc "select 'road_edge='||count(*) from road_edge"
PSQL -tAc "select 'track_raw='||count(*)||'（移动18+停留13）' from track_raw"

echo "=== 1) 速度尖峰剔除跳点（前后两段都 >150 km/h） ==="
PSQL -c "select seq, 'spike' as flag from spikes;"
PSQL -tAc "select '参与匹配的移动点='||count(*) from matched_naive"

echo "=== 2) 逐点最近投影：准确率与偏移 ==="
PSQL -c "select count(*) filter (where edge_id = truth) as correct, count(*) as total, round(avg(offset_m)::numeric,1) as avg_offset_m from matched_naive where seq < 17;"
PSQL -c "select seq, truth, edge_id as nearest, round(offset_m::numeric,1) as offset_m, case when edge_id=truth then '对' else '错' end as res from matched_naive where seq in (8,10,11,12,13) order by seq;"

echo "=== 3) Viterbi 匹配（邻接切换 80m / 非邻接 1500m） ==="
PSQL -c "select count(*) filter (where v.edge_id = t.truth) as correct, count(*) as total from viterbi_result v join track_raw t on t.seq=v.seq where v.seq < 17;"
PSQL -c "select v.seq, t.truth, n.edge_id as nearest, v.edge_id as viterbi, round(v.offset_m::numeric,1) as offset_m, round(v.cost::numeric,1) as cost from viterbi_result v join track_raw t on t.seq=v.seq join matched_naive n on n.seq=v.seq where v.seq in (8,11,13,14) order by v.seq;"
PSQL -c "select string_agg(edge_id, ' → ' order by min_seq) as viterbi_road_sequence from (select edge_id, min(seq) as min_seq from (select seq, edge_id, sum(is_change) over (order by seq) as grp from (select seq, edge_id, case when edge_id = lag(edge_id) over (order by seq) then 0 else 1 end as is_change from viterbi_result) a) b group by grp, edge_id) c;"

echo "=== 4) 停留识别（R=30m，最短 60s） ==="
PSQL -c "select * from detect_stay(1, 30, 60);"
PSQL -c "with p as (select seq, lat, lng, dist_m(lag(lat) over w, lag(lng) over w, lat, lng) as d from track_raw where uid=1 window w as (order by seq)) select round(sum(d) filter (where seq < 18)::numeric,1) as raw_move_m_with_spike, round(sum(d) filter (where seq >= 18)::numeric,1) as stay_jitter_m from p;"

echo "=== 5) 可退开关：把切换惩罚调 0 → Viterbi 退化成逐点最近；恢复参数后回到 100% ==="
PSQL -q -c "update match_param set val=0 where name in ('penalty_adj','penalty_jump');"
PSQL -q -c "truncate viterbi_result; insert into viterbi_result select * from run_viterbi();"
echo -n "penalty=0 时正确率: "
PSQL -tAc "select count(*) filter (where v.edge_id=t.truth)||'/'||count(*) from viterbi_result v join track_raw t on t.seq=v.seq where v.seq<17;"
PSQL -q -c "update match_param set val=80 where name='penalty_adj'; update match_param set val=1500 where name='penalty_jump';"
PSQL -q -c "truncate viterbi_result; insert into viterbi_result select * from run_viterbi();"
echo -n "penalty 恢复后正确率: "
PSQL -tAc "select count(*) filter (where v.edge_id=t.truth)||'/'||count(*) from viterbi_result v join track_raw t on t.seq=v.seq where v.seq<17;"

docker rm -f "$C" >/dev/null