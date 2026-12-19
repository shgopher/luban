# 43.13 日志压缩与消息安全示例

对应 [43.13 日志压缩与消息安全](../../../v2/L4-组件与技术/43-消息队列/43.13-日志压缩与消息安全.md)。

- `setup_kafka.sh`：启动 `kafka-compact`（KRaft 单节点，19092）和 `kafka-sec`（SASL PLAIN + StandardAuthorizer，19192）；RabbitMQ 容器 `rabbit43`（5673/15673，用户 luban/LubanPass123!）。
- `compaction_test.sh` → `raw_compaction.txt`：topic `users-compact`（compact 策略）验证相同 key 只保留最新值、`null` payload 墓碑删除、第二轮清理后墓碑消失（`delete.retention.ms`）。
- `kafka_security_test.sh` → `raw_kafka_security.txt`：admin 写入 `secure-orders`；无凭据超时、错误密码 `SaslAuthenticationException`；给 alice 授予 topic Read + group Read 后可消费；alice 生产报 `ClusterAuthorizationException`，bob 消费报 `TopicAuthorizationException`。
- `rabbit_exchanges.sh` → `raw_rabbit.txt`：RabbitMQ 管理 API 实测 direct / fanout / topic / headers 四种 exchange 路由匹配与不匹配。
- `teardown.sh`：清理容器。

镜像：`apache/kafka:4.3.2`、`rabbitmq:3.13-management`。边界：未测 Kafka TLS、RabbitMQ 集群/镜像队列，正文已注明。
