#!/bin/bash
cd /tmp/luban624
rm -f exp-a2.out
docker run --rm --network luban624-net -v /tmp/luban624/sql:/sql:ro -e JAVA_TOOL_OPTIONS="-Xmx384m" luban624-flink:1.18.1 /opt/flink/bin/sql-client.sh -f /sql/01-job-eo.sql > exp-a2-submit.log 2>&1
JID=$(curl -s localhost:18081/jobs/overview | python3 -c "import sys,json; print(json.load(sys.stdin)['jobs'][0]['jid'])")
echo "JID=$JID"
for i in $(seq 1 30); do
  ST=$(curl -s localhost:18081/jobs/$JID | python3 -c "import sys,json; print(json.load(sys.stdin)['state'])")
  CP=$(curl -s localhost:18081/jobs/$JID/checkpoints | python3 -c "import sys,json; print(json.load(sys.stdin)['counts']['completed'])")
  [ "$ST" = "RUNNING" ] && [ "$CP" -ge 2 ] && break
  sleep 1
done
echo "ready state=$ST completed=$CP"
docker exec luban624-kafka bash -c 'for i in $(seq 1 400); do echo "{\"id\":$i}"; sleep 0.05; done | /opt/kafka/bin/kafka-console-producer.sh --bootstrap-server kafka:9092 --topic eo-src' >/tmp/luban624/producer.log 2>&1 &
PROD=$!
sleep 1
for t in $(seq 1 7); do
  docker exec luban624-kafka /opt/kafka/bin/kafka-console-consumer.sh --bootstrap-server kafka:9092 --topic eo-out --from-beginning --isolation-level read_uncommitted --timeout-ms 900 2>/dev/null | grep -c '"id"' > /tmp/luban624/u.txt &
  P1=$!
  docker exec luban624-kafka /opt/kafka/bin/kafka-console-consumer.sh --bootstrap-server kafka:9092 --topic eo-out --from-beginning --isolation-level read_committed --timeout-ms 900 2>/dev/null | grep -c '"id"' > /tmp/luban624/c.txt &
  P2=$!
  wait $P1 $P2
  U=$(cat /tmp/luban624/u.txt); C=$(cat /tmp/luban624/c.txt)
  CP=$(curl -s localhost:18081/jobs/$JID/checkpoints | python3 -c "import sys,json; d=json.load(sys.stdin); c=d['counts']; print(str(c['completed'])+'/'+str(c['total'])+' complete, failed='+str(c['failed']))")
  echo "t=$t checkpoints=$CP uncommitted=$U committed=$C" | tee -a exp-a2.out
done
wait $PROD
sleep 3
docker exec luban624-kafka /opt/kafka/bin/kafka-console-consumer.sh --bootstrap-server kafka:9092 --topic eo-out --from-beginning --isolation-level read_committed --timeout-ms 1500 2>/dev/null > /tmp/luban624/final-out.txt
C=$(grep -c '"id"' /tmp/luban624/final-out.txt)
D=$(sed 's/.*"id":\([0-9]*\).*/\1/' /tmp/luban624/final-out.txt | sort -n | uniq | wc -l | tr -d ' ')
echo "final read_committed=$C distinct_ids=$D" | tee -a exp-a2.out
echo "== checkpoint counts ==" | tee -a exp-a2.out
curl -s localhost:18081/jobs/$JID/checkpoints | python3 -c "import sys,json; print(json.dumps(json.load(sys.stdin)['counts'],ensure_ascii=False))" | tee -a exp-a2.out
echo "== transaction states ==" | tee -a exp-a2.out
docker exec luban624-kafka /opt/kafka/bin/kafka-transactions.sh --bootstrap-server kafka:9092 list 2>/dev/null | awk 'NR>1 && NF{print $NF}' | sort | uniq -c | tee -a exp-a2.out
echo "JID=$JID" | tee -a exp-a2.out
