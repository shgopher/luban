#!/bin/bash
cd /tmp/luban624
rm -f exp-c.out
docker run --rm --network luban624-net -v /tmp/luban624/sql:/sql:ro -e JAVA_TOOL_OPTIONS="-Xmx384m" luban624-flink:1.18.1 /opt/flink/bin/sql-client.sh -f /sql/02-job-atleast.sql > exp-c-submit.log 2>&1
JID=$(curl -s localhost:18081/jobs/overview | python3 -c "import sys,json; js=json.load(sys.stdin)['jobs']; print([j['jid'] for j in js if j['name']=='eo-kafka-sink-at-least-once'][0])")
echo "JID=$JID" | tee -a exp-c.out
for i in $(seq 1 30); do
  ST=$(curl -s localhost:18081/jobs/$JID | python3 -c "import sys,json; print(json.load(sys.stdin)['state'])")
  CP=$(curl -s localhost:18081/jobs/$JID/checkpoints | python3 -c "import sys,json; print(json.load(sys.stdin)['counts']['completed'])")
  [ "$ST" = "RUNNING" ] && [ "$CP" -ge 2 ] && break
  sleep 1
done
echo "ready state=$ST completed=$CP" | tee -a exp-c.out
docker exec luban624-kafka bash -c 'for i in $(seq 1 400); do echo "{\"id\":$i}"; sleep 0.05; done | /opt/kafka/bin/kafka-console-producer.sh --bootstrap-server kafka:9092 --topic eo-src-alo' >/tmp/luban624/producer-c.log 2>&1 &
PROD=$!
sleep 8
echo "kill TM at $(date +%s)" | tee -a exp-c.out
docker kill luban624-tm >/dev/null
sleep 2
docker start luban624-tm >/dev/null
echo "restart TM at $(date +%s)" | tee -a exp-c.out
for i in $(seq 1 10); do
  sleep 2
  ST=$(curl -s localhost:18081/jobs/$JID | python3 -c "import sys,json; print(json.load(sys.stdin)['state'])" 2>/dev/null)
  echo "poll=$i state=$ST" | tee -a exp-c.out
done
wait $PROD
sleep 5
echo "== final ==" | tee -a exp-c.out
docker exec luban624-kafka /opt/kafka/bin/kafka-console-consumer.sh --bootstrap-server kafka:9092 --topic eo-out-alo --from-beginning --timeout-ms 1500 2>/dev/null > /tmp/luban624/final-out-alo.txt
C=$(grep -c '"id"' /tmp/luban624/final-out-alo.txt)
D=$(sed 's/.*"id":\([0-9]*\).*/\1/' /tmp/luban624/final-out-alo.txt | sort -n | uniq | wc -l | tr -d ' ')
echo "total_records=$C distinct_ids=$D duplicates=$((C-D))" | tee -a exp-c.out
echo "== duplicate ids (first 12) ==" | tee -a exp-c.out
sed 's/.*"id":\([0-9]*\).*/\1/' /tmp/luban624/final-out-alo.txt | sort -n | uniq -c | awk '$1>1{print $2" x"$1}' | head -12 | tr '\n' ' ' | tee -a exp-c.out; echo | tee -a exp-c.out
echo "== checkpoints ==" | tee -a exp-c.out
curl -s localhost:18081/jobs/$JID/checkpoints | python3 -c "import sys,json; print(json.dumps(json.load(sys.stdin)['counts'],ensure_ascii=False))" | tee -a exp-c.out
echo "JID=$JID" | tee -a exp-c.out
