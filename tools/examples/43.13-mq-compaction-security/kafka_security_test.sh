#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
B=localhost:19192; K=/opt/kafka/bin
docker exec kafka-sec bash -c 'cat > /tmp/admin.properties <<EOP
security.protocol=SASL_PLAINTEXT
sasl.mechanism=PLAIN
sasl.jaas.config=org.apache.kafka.common.security.plain.PlainLoginModule required username="admin" password="admin-secret";
EOP
cat > /tmp/alice.properties <<EOP
security.protocol=SASL_PLAINTEXT
sasl.mechanism=PLAIN
sasl.jaas.config=org.apache.kafka.common.security.plain.PlainLoginModule required username="alice" password="alice-secret";
EOP
cat > /tmp/bob.properties <<EOP
security.protocol=SASL_PLAINTEXT
sasl.mechanism=PLAIN
sasl.jaas.config=org.apache.kafka.common.security.plain.PlainLoginModule required username="bob" password="bob-secret";
EOP
cat > /tmp/wrong.properties <<EOP
security.protocol=SASL_PLAINTEXT
sasl.mechanism=PLAIN
sasl.jaas.config=org.apache.kafka.common.security.plain.PlainLoginModule required username="alice" password="wrong-password";
EOP'

echo "=== Kafka 4.3.2：SASL/PLAIN + StandardAuthorizer ACL 实测 ==="
docker exec kafka-sec $K/kafka-topics.sh --bootstrap-server $B --command-config /tmp/admin.properties \
  --delete --topic secure-orders >/dev/null 2>&1 || true
sleep 2
docker exec kafka-sec $K/kafka-topics.sh --bootstrap-server $B --command-config /tmp/admin.properties \
  --create --topic secure-orders --partitions 1 --replication-factor 1
echo "--- 无凭据访问（预期超时/无法完成 SASL 握手） ---"
docker exec kafka-sec $K/kafka-topics.sh --bootstrap-server $B --list 2>&1 | grep -E 'TimeoutException|Error while' | head -2 || true
echo "--- 错误密码（预期 SaslAuthenticationException） ---"
docker exec kafka-sec $K/kafka-topics.sh --bootstrap-server $B --command-config /tmp/wrong.properties --list 2>&1 | grep -E 'SaslAuthentication|AuthenticationException|TimeoutException' | head -2 || true
echo "--- admin 写入一条消息 ---"
printf 'hello-secure\n' | docker exec -i kafka-sec $K/kafka-console-producer.sh --bootstrap-server $B \
  --topic secure-orders --command-config /tmp/admin.properties 2>/dev/null
echo "--- 仅授予 alice 对 secure-orders 的 Read 和 group 的 Read ---"
docker exec kafka-sec $K/kafka-acls.sh --bootstrap-server $B --command-config /tmp/admin.properties --add \
  --allow-principal User:alice --operation Read --topic secure-orders 2>&1 | grep -E 'principal|Adding' | head -3
docker exec kafka-sec $K/kafka-acls.sh --bootstrap-server $B --command-config /tmp/admin.properties --add \
  --allow-principal User:alice --operation Read --group '*' 2>&1 | grep -E 'principal|Adding' | head -3
echo "--- alice 消费（预期成功读到 hello-secure） ---"
docker exec kafka-sec $K/kafka-console-consumer.sh --bootstrap-server $B --topic secure-orders --from-beginning \
  --timeout-ms 2500 --command-config /tmp/alice.properties --group alice-group 2>&1 | grep -E 'hello-secure|Processed' || true
echo "--- alice 生产（预期被拒绝：无 Write 权限） ---"
printf 'bad\n' | docker exec -i kafka-sec $K/kafka-console-producer.sh --bootstrap-server $B \
  --topic secure-orders --command-config /tmp/alice.properties 2>&1 | grep -E 'AuthorizationException|Authorization failed' | head -2 || true
echo "--- bob 消费（预期被拒绝：无 Read 权限） ---"
docker exec kafka-sec $K/kafka-console-consumer.sh --bootstrap-server $B --topic secure-orders --from-beginning \
  --timeout-ms 2500 --command-config /tmp/bob.properties --group bob-group 2>&1 | grep -E 'TopicAuthorizationException|Not authorized' | head -2 || true
