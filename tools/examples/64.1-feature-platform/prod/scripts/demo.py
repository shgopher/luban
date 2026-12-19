"""Feast 0.40.0 + Redis 7.4.12 生产版演示：历史拼接、物化、在线读取、失败路径与回退。

在 feature_repo 目录下运行：python /scripts/demo.py
前置：Redis 容器 luban641-redis 已启动；已执行 prepare_data.py 与 feast apply。
"""
import logging
import shutil
import time
from pathlib import Path

import pandas as pd
import redis
from feast import FeatureStore

from prepare_data import build

logging.getLogger().setLevel(logging.ERROR)

USERS = ["u1", "u2", "u3", "u4", "u5"]
LABEL_TIME = pd.Timestamp("2026-10-28", tz="UTC")      # 第 100 天：训练样本的 label_time
SERVE_TIME = pd.Timestamp("2026-11-07", tz="UTC")      # 第 110 天：第一次物化的截止时间
NOW_TIME = pd.Timestamp("2026-12-17T12:00:00", tz="UTC")  # 模拟线上当前时刻
BAD_TIME = pd.Timestamp("2026-12-17T15:00:00", tz="UTC")  # 坏批次物化时刻
START_TIME = pd.Timestamp("2026-07-01", tz="UTC")
PARQUET = Path("data/user_level.parquet")
GOOD = Path("data/user_level_good.parquet")

store = FeatureStore(repo_path=".")
rds = redis.Redis(host="luban641-redis", port=6379)


def show(pair):
    level, rank = pair
    if level is None or (isinstance(level, float) and pd.isna(level)):
        return "none"
    return f"{level}({int(rank)})"


def offline(view: str, when: pd.Timestamp) -> dict:
    """Feast 历史检索：point-in-time join。"""
    entity_df = pd.DataFrame({"user_id": USERS, "event_timestamp": [when] * len(USERS)})
    df = store.get_historical_features(
        entity_df=entity_df,
        features=[f"{view}:level", f"{view}:level_rank"],
    ).to_df()
    out = {u: (None, None) for u in USERS}
    for _, row in df.iterrows():
        out[row["user_id"]] = (row["level"], row["level_rank"])
    return out


def online() -> dict:
    resp = store.get_online_features(
        features=["user_level:level", "user_level:level_rank"],
        entity_rows=[{"user_id": u} for u in USERS],
    ).to_dict()
    return {u: (l, r) for u, l, r in zip(resp["user_id"], resp["level"], resp["level_rank"])}


def replay(expected: dict, actual: dict) -> int:
    """日志回放比对：逐用户比离线值（按 serving_time 重算）与线上值。"""
    bad = 0
    for u in USERS:
        e = expected[u]
        a = actual[u]
        ok = e[0] == a[0]
        if not ok:
            bad += 1
        print(f"  {u}: offline={show(e):<12} online={show(a):<12} match={ok}")
    return bad


def find_key(uid: str) -> bytes:
    for k in rds.keys("*"):
        if uid.encode() in k:
            return k
    raise RuntimeError(f"online key for {uid} not found")


print("=== 1. 离线历史拼接：label_time = 2026-10-28（第 100 天）===")
avail = offline("user_level", LABEL_TIME)
by_event = offline("user_level_by_event", LABEL_TIME)
print(f"{'user':<4} {'user_level(可用时点轴)':<22} {'user_level_by_event(事件时间轴)':<28} leak?")
leaks = 0
for u in USERS:
    leak = avail[u][0] != by_event[u][0]
    if leak:
        leaks += 1
    print(f"{u:<4} {show(avail[u]):<22} {show(by_event[u]):<28} {leak}")
print(f"按事件时间轴拼接，5 个样本中 {leaks} 个把未来才产出的行拼了进来")

print("\n=== 2. 物化到在线存储（2026-07-01 → 2026-11-07），再读在线特征 ===")
store.materialize(start_date=START_TIME.to_pydatetime(), end_date=SERVE_TIME.to_pydatetime())
keys = rds.keys("*")
ttls = [rds.ttl(k) for k in keys]
print(f"Redis DBSIZE = {len(keys)}，key TTL 范围 = [{min(ttls)}, {max(ttls)}] 秒")
online_110 = online()
print(f"{'user':<4} {'offline@2026-11-07':<20} online")
for u in USERS:
    print(f"{u:<4} {show(offline('user_level', SERVE_TIME)[u]):<20} {show(online_110[u])}")
bad = sum(offline("user_level", SERVE_TIME)[u][0] != online_110[u][0] for u in USERS)
print(f"离线按同一时刻重放 vs 在线：不一致 {bad}/5")

print("\n=== 3. 失败路径 A：在线同步没跟上（serving_time 推进到 2026-12-17）===")
now_off = offline("user_level", NOW_TIME)
print("-- 只跑离线、没跑在线同步时，日志回放：")
bad = replay(now_off, online())
print(f"不一致 {bad}/5（{bad / 5 * 100:.0f}%）→ 判定在线值陈旧，触发 materialize-incremental")
store.materialize_incremental(end_date=NOW_TIME.to_pydatetime())
print("-- materialize-incremental 之后，日志回放：")
bad = replay(now_off, online())
print(f"不一致 {bad}/5")

print("\n=== 4. 失败路径 B：在线 key 过期/缺失 ===")
k_u2 = find_key("u2")
rds.expire(k_u2, 1)
time.sleep(2)
after = online()
print(f"u2 在线值 = {show(after['u2'])}（key 已过期）")
if after["u2"][0] is None:
    print("服务降级：u2 缺失 → level=unknown level_rank=0 reason=missing_online_feature")
store.materialize(start_date=START_TIME.to_pydatetime(), end_date=NOW_TIME.to_pydatetime())
print(f"重新物化后 u2 在线值 = {show(online()['u2'])}，在线回放不一致 {sum(now_off[u][0] != online()[u][0] for u in USERS)}/5")

print("\n=== 5. 可退：坏批次回填后，怎么退回去 ===")
shutil.copy(PARQUET, GOOD)
before_bad = online()
build(str(PARQUET), bad_u4=True)
print("坏批次写入 u4 basic(1) 事件时间 2026-12-07，执行物化：")
store.materialize(start_date=START_TIME.to_pydatetime(), end_date=BAD_TIME.to_pydatetime())
after_bad = online()
changed = [u for u in USERS if before_bad[u][0] != after_bad[u][0]]
print(f"在线值变化：{[(u, show(before_bad[u]), show(after_bad[u])) for u in changed]}")
print(f"对照上一版好快照：不一致 {sum(before_bad[u][0] != after_bad[u][0] for u in USERS)}/5 → 触发回滚")

shutil.copy(GOOD, PARQUET)
store.materialize(start_date=START_TIME.to_pydatetime(), end_date=BAD_TIME.to_pydatetime())
naive = online()
print(f"直接恢复旧快照再物化后 u4 = {show(naive['u4'])}（Feast 跳过事件时间不新于在线值的行，没退回）")

rds.delete(find_key("u4"))
store.materialize(start_date=START_TIME.to_pydatetime(), end_date=BAD_TIME.to_pydatetime())
restored = online()
print(f"删除 u4 在线 key 后再物化，u4 = {show(restored['u4'])}")
print(f"与回滚前的好快照比对：不一致 {sum(before_bad[u][0] != restored[u][0] for u in USERS)}/5")

GOOD.unlink(missing_ok=True)
print("\n完成：历史拼接 / 物化 / 同步滞后 / key 过期 / 坏批次回滚 全部实跑。")