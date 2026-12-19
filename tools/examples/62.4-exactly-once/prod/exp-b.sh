#!/bin/bash
cd /tmp/luban624
rm -f exp-b.out
docker run --rm --network luban624-net -v /tmp/luban624/sql:/sql:ro -e JAVA_TOOL_OPTIONS="-Xmx384m" luban624-flink:1.18.1 /opt/flink/bin/sql-client.sh -f /sql/04-job-eo-recovery.sql > exp-b-submit.log 2>&1
JID=$(curl -s localhost:18081/jobs/overview | python3 -c "import sys,json; js=json.load(sys.stdin)['jobs']; print([j['jid'] for j in js if j['name']=='eo-kafka-sink-recover'][0])")
echo "JID=$JID" | tee -a exp-b.out
for i in $(seq 1 30); do
  ST=$(curl -s localhost:18081/jobs/$JID | python3 -c "import sys,json; print(json.load(sys.stdin)['state'])")
  CP=$(curl -s localhost:18081/jobs/$JID/checkpoints | python3 -c "import sys,json; print(json.load(sys.stdin)['counts']['completed'])")
  [ "$ST" = "RUNNING" ] && [ "$CP" -ge 2 ] && break
  sleep 1
done
echo "ready state=$ST completed=$CP" | tee -a exp-b.out
# 400 条，20 条/秒，约 20 秒
docker exec luban624-kafka bash -c 'for i in $(seq 1 400); do echo "{\"id\":$i}"; sleep 0.05; done | /opt/kafka/bin/kafka-console-producer.sh --bootstrap-server kafka:9092 --topic eo-src-r' >/tmp/luban624/producer-b.log 2>&1 &
PROD=$!
sleep 8
echo "kill TM at $(date +%s)" | tee -a exp-b.out
docker kill luban624-tm >/dev/null
sleep 2
docker start luban624-tm >/dev/null
echo "restart TM at $(date +%s)" | tee -a exp-b.out
for i in $(seq 1 12); do
  sleep 2
  ST=$(curl -s localhost:18081/jobs/$JID | python3 -c "import sys,json; print(json.load(sys.stdin)['state'])" 2>/dev/null)
  CNT=$(docker exec luban624-kafka /opt/kafka/bin/kafka-console-consumer.sh --bootstrap-server kafka:9092 --topic eo-out-r --from-beginning --isolation-level read_committed --timeout-ms 500 2>/dev/null | grep -c '"id"')
  echo "poll=$i state=$ST committed=$CNT" | tee -a exp-b.out
done
wait $PROD
sleep 5
echo "== final ==" | tee -a exp-b.out
docker exec luban624-kafka /opt/kafka/bin/kafka-console-consumer.sh --bootstrap-server kafka:9092 --topic eo-out-r --from-beginning --isolation-level read_committed --timeout-ms 1500 2>/dev/null > /tmp/luban624/final-out-r.txt
C=$(grep -c '"id"' /tmp/luban624/final-out-r.txt)
D=$(sed 's/.*"id":\([0-9]*\).*/\1/' /tmp/luban624/final-out-r.txt | sort -n | uniq | wc -l | tr -d ' ')
echo "read_committed=$C distinct_ids=$D" | tee -a exp-b.out
echo "== job ==" | tee -a exp-b.out
curl -s localhost:18081/jobs/$JID | python3 -c "import sys,json; d=json.load(sys.stdin); print('state',d['state'],'restarts',d.get('status-counts',{}).get('RESTARTING',0))" | tee -a exp-b.out
echo "== checkpoints ==" | tee -a exp-b.out
curl -s localhost:18081/jobs/$JID/checkpoints | python3 -c "import sys,json; print(json.dumps(json.load(sys.stdin)['counts'],ensure_ascii=False))" | tee -a exp-b.out
echo "== transactions ==" | tee -a exp-b.out
docker exec luban624-kafka /opt/kafka/bin/kafka-transactions.sh --bootstrap-server kafka:9092 list 2>/dev/null | awk 'NR>1 && NF && $1 ~ /flink-eo-recover/ {print $NF}' | sort | uniq -c | tee -a exp-b.out
echo "JID=$JID" | tee -a exp-b.out
