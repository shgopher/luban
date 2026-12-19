# 43.12 消息契约与 Schema Registry 示例

对应 [43.12 消息契约与 Schema Registry](../../../v2/L4-组件与技术/43-消息队列/43.12-消息契约与SchemaRegistry.md)。

- `setup.sh`：在 Docker 网络 `sr43` 启动 `apache/kafka:4.3.2`（内网 29092 + 宿主机 19292）和 `confluentinc/cp-schema-registry:7.6.1`（宿主机 18081）。
- `v1.avsc` / `v2_default.avsc` / `v3_required.avsc` / `v4_remove_amount.avsc`：Avro schema 演进样本。
- `run.sh` → `raw.txt`：真实 REST 回显：BACKWARD 注册 v1/v2（带 default 字段成功）、v3（无 default 字段 409 `READER_FIELD_MISSING_DEFAULT_VALUE`）、切 FORWARD 后 v3 成功 id=3、v4 删除无 default 字段 409、重复注册幂等返回 id=2、JSON Schema BACKWARD 加可选字段 409/切 FORWARD 后成功 id=5。
- `teardown.sh`：清理容器与网络。

边界：Registry REST 层兼容/注册实测；未测客户端序列化器实际收发、Protobuf、多 Registry/多副本 Kafka、认证授权。
