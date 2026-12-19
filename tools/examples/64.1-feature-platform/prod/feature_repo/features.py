from datetime import timedelta

from feast import Entity, FeatureView, Field, FileSource
from feast.types import Int64, String

# 实体：特征是「谁」的。这里用 user_id 关联训练样本和线上请求。
user = Entity(name="user", join_keys=["user_id"])

# 正确的时间轴：把「可用时点」当作 Feast 的 event_timestamp，
# 这样 point-in-time join 截断的就是「那一刻已经产出的值」。
source_available = FileSource(
    name="user_level_available_source",
    path="data/user_level.parquet",
    timestamp_field="created_timestamp",
)

# 对照组（错误示范）：用业务事件时间当时间轴，会拼进「事件在过去、产出在未来」的迟到行。
source_event = FileSource(
    name="user_level_event_source",
    path="data/user_level.parquet",
    timestamp_field="event_timestamp",
)

user_level = FeatureView(
    name="user_level",
    entities=[user],
    ttl=timedelta(days=365),
    schema=[
        Field(name="level", dtype=String),
        Field(name="level_rank", dtype=Int64),
    ],
    source=source_available,
)

user_level_by_event = FeatureView(
    name="user_level_by_event",
    entities=[user],
    ttl=timedelta(days=365),
    schema=[
        Field(name="level", dtype=String),
        Field(name="level_rank", dtype=Int64),
    ],
    source=source_event,
)
