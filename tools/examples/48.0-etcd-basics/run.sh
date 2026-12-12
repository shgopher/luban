#!/bin/bash
# 48.0-etcd-basics 一键起环境并跑完生产版全部操作，输出落在本目录 raw.txt
# 用法：./run.sh && ./teardown.sh
# 注意：etcd v3.5 镜像里没有 sh，所有重定向都在宿主机一侧做
set -u
R="$(cd "$(dirname "$0")" && pwd)/raw.txt"
: > "$R"
say(){ echo "$*" >>"$R"; }
step(){ echo "" >>"$R"; echo "\$ $*" >>"$R"; }

say "# 环境：$(uname -srm)"
say "# Docker: $(docker version --format '{{.Server.Version}}')"
say "# 镜像：quay.io/coreos/etcd:v3.5.21（单节点，客户端端口只绑 127.0.0.1）"

############ 装 ############
docker rm -f etcd0 >/dev/null 2>&1 || true
step 'docker run -d --name etcd0 -p 127.0.0.1:2379:2379 quay.io/coreos/etcd:v3.5.21 etcd --name etcd0 --advertise-client-urls http://127.0.0.1:2379 --listen-client-urls http://0.0.0.0:2379'
docker run -d --name etcd0 -p 127.0.0.1:2379:2379 quay.io/coreos/etcd:v3.5.21 etcd --name etcd0 --advertise-client-urls http://127.0.0.1:2379 --listen-client-urls http://0.0.0.0:2379 >>"$R" 2>&1
for i in $(seq 1 30); do docker logs etcd0 2>&1 | grep -q "ready to serve client requests" && break; sleep 1; done

############ 起 ############
step 'docker logs etcd0 2>&1 | grep "ready to serve client requests"'
docker logs etcd0 2>&1 | grep "ready to serve client requests" >>"$R" 2>&1
step 'docker ps --format "{{.Names}} {{.Image}} {{.Status}} {{.Ports}}" | grep etcd0'
docker ps --format "{{.Names}} {{.Image}} {{.Status}} {{.Ports}}" | grep etcd0 >>"$R" 2>&1
step 'docker exec etcd0 etcdctl version'
docker exec etcd0 etcdctl version >>"$R" 2>&1
step 'docker exec etcd0 sh -c "echo hi"'
docker exec etcd0 sh -c "echo hi" >>"$R" 2>&1
echo "(exit=$?)" >>"$R"

############ 连 ############
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 endpoint health'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 endpoint health >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 endpoint status -w table'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 endpoint status -w table >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 member list -w table'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 member list -w table >>"$R" 2>&1
step 'curl -s http://127.0.0.1:2379/health'
curl -s http://127.0.0.1:2379/health >>"$R" 2>&1; echo >>"$R"

############ 验 1：put / get / del 与 revision ############
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /cfg/order/prod/timeout 500ms'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /cfg/order/prod/timeout 500ms >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /cfg/order/prod/timeout'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /cfg/order/prod/timeout >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /cfg/order/prod/timeout -w json'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /cfg/order/prod/timeout -w json >>"$R" 2>&1
step 'echo "L2NmZy9vcmRlci9wcm9kL3RpbWVvdXQ=" | base64 -d; echo; echo "NTAwbXM=" | base64 -d'
(echo "L2NmZy9vcmRlci9wcm9kL3RpbWVvdXQ=" | base64 -d; echo; echo "NTAwbXM=" | base64 -d; echo) >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /cfg/order/prod/timeout 5000ms'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /cfg/order/prod/timeout 5000ms >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /cfg/order/prod/timeout --rev=2'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /cfg/order/prod/timeout --rev=2 >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /cfg/order/prod/retry 2'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /cfg/order/prod/retry 2 >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /cfg/pay/prod/timeout 300ms'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /cfg/pay/prod/timeout 300ms >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get --prefix /cfg/'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get --prefix /cfg/ >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 del /cfg/pay/prod/timeout'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 del /cfg/pay/prod/timeout >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /cfg/pay/prod/timeout'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /cfg/pay/prod/timeout >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 del /cfg/pay/prod/timeout'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 del /cfg/pay/prod/timeout >>"$R" 2>&1

############ 验 2 ############
step '(docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 watch --prefix /cfg/ > /tmp/watch1.log 2>&1 &)'
: > /tmp/watch1.log
(docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 watch --prefix /cfg/ > /tmp/watch1.log 2>&1 &)
sleep 2
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /cfg/order/prod/timeout 800ms'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /cfg/order/prod/timeout 800ms >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /cfg/order/prod/retry 3'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /cfg/order/prod/retry 3 >>"$R" 2>&1
sleep 2
say '--- watch 端（第一个终端）收到的内容 ---'
cat /tmp/watch1.log >>"$R" 2>&1
pkill -f 'watch --prefix /cfg/' 2>/dev/null || true
sleep 1
say '--- 另开 watch，指定 --rev=2：把 2 号修订以来发生过的事全部补放一遍 ---'
step '(docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 watch --rev=2 --prefix /cfg/ > /tmp/watch2.log 2>&1 &)'
: > /tmp/watch2.log
(docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 watch --rev=2 --prefix /cfg/ > /tmp/watch2.log 2>&1 &)
sleep 3
cat /tmp/watch2.log >>"$R" 2>&1
pkill -f 'watch --rev=2 --prefix' 2>/dev/null || true
sleep 1

############ 失败路径：压缩 ############
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 compact 5'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 compact 5 >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /cfg/order/prod/timeout --rev=2'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /cfg/order/prod/timeout --rev=2 >>"$R" 2>&1
step 'timeout 5 docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 watch --rev=2 --prefix /cfg/'
timeout 5 docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 watch --rev=2 --prefix /cfg/ >>"$R" 2>&1
echo "(exit=$?)" >>"$R"

############ 验 3 ############
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 lease grant 6'
GOUT=$(docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 lease grant 6 2>&1)
echo "$GOUT" >>"$R"
LID=$(echo "$GOUT" | awk '{print $2}')
echo "" >>"$R"; echo "\$ docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /sd/order-svc/10.0.0.7 10.0.0.7:9000 --lease=$LID" >>"$R"
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /sd/order-svc/10.0.0.7 10.0.0.7:9000 --lease="$LID" >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /sd/order-svc/10.0.0.7'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /sd/order-svc/10.0.0.7 >>"$R" 2>&1
echo "" >>"$R"; echo "\$ docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 lease timetolive $LID" >>"$R"
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 lease timetolive "$LID" >>"$R" 2>&1
step 'sleep 8   # 不续约，等它过期'
sleep 8
echo "" >>"$R"; echo "\$ docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 lease timetolive $LID   # 8 秒后再查" >>"$R"
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 lease timetolive "$LID" >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /sd/order-svc/10.0.0.7'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /sd/order-svc/10.0.0.7 >>"$R" 2>&1
echo "" >>"$R"; echo "\$ docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /sd/x 1 --lease=$LID   # 拿已过期的租约写" >>"$R"
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /sd/x 1 --lease="$LID" >>"$R" 2>&1
say '--- 续约：TTL 300 的租约挂上 keep-alive ---'
G2=$(docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 lease grant 300 2>&1)
echo "\$ docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 lease grant 300" >>"$R"
echo "$G2" >>"$R"
LID2=$(echo "$G2" | awk '{print $2}')
echo "\$ docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /sd/tmp hello --lease=$LID2" >>"$R"
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 put /sd/tmp hello --lease="$LID2" >>"$R" 2>&1
echo "\$ timeout 5 docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 lease keep-alive $LID2" >>"$R"
timeout 5 docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 lease keep-alive "$LID2" >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /sd/tmp'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /sd/tmp >>"$R" 2>&1
echo "\$ docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 lease revoke $LID2   # 主动吊销，不等到期" >>"$R"
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 lease revoke "$LID2" >>"$R" 2>&1
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /sd/tmp'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /sd/tmp >>"$R" 2>&1

############ 验 4：txn ############
say ''
say '$ docker exec -i etcd0 etcdctl --endpoints=127.0.0.1:2379 txn <<EOF'
say 'mod("/cfg/order/prod/timeout") > "0"'
say ''
say 'put /cfg/order/prod/timeout 800ms'
say ''
say 'put /cfg/order/prod/timeout 500ms'
say ''
say 'EOF'
docker exec -i etcd0 etcdctl --endpoints=127.0.0.1:2379 txn <<'TXN' >>"$R" 2>&1
mod("/cfg/order/prod/timeout") > "0"

put /cfg/order/prod/timeout 800ms

put /cfg/order/prod/timeout 500ms

TXN
say '--- 第二次：条件故意写错（mod = 999），走失败分支 ---'
say '$ docker exec -i etcd0 etcdctl --endpoints=127.0.0.1:2379 txn <<EOF'
say 'mod("/cfg/order/prod/timeout") = "999"'
say ''
say 'put /cfg/order/prod/timeout 800ms'
say ''
say 'put /cfg/order/prod/timeout 500ms'
say ''
say 'EOF'
docker exec -i etcd0 etcdctl --endpoints=127.0.0.1:2379 txn <<'TXN2' >>"$R" 2>&1
mod("/cfg/order/prod/timeout") = "999"

put /cfg/order/prod/timeout 800ms

put /cfg/order/prod/timeout 500ms

TXN2
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /cfg/order/prod/timeout'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 get /cfg/order/prod/timeout >>"$R" 2>&1

############ 失败路径：txn 不带 -i ############
say ''
say '$ docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 txn <<EOF   # 故意不带 -i'
say 'mod("/cfg/order/prod/timeout") > "0"'
say ''
say 'put /cfg/order/prod/timeout 800ms'
say ''
say 'put /cfg/order/prod/timeout 500ms'
say ''
say 'EOF'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2379 txn <<'TXN3' >>"$R" 2>&1
mod("/cfg/order/prod/timeout") > "0"

put /cfg/order/prod/timeout 800ms

put /cfg/order/prod/timeout 500ms

TXN3
echo "(exit=$?)" >>"$R"

############ 失败路径：连错端口 ############
step 'docker exec etcd0 etcdctl --endpoints=127.0.0.1:2399 endpoint health'
docker exec etcd0 etcdctl --endpoints=127.0.0.1:2399 endpoint health >>"$R" 2>&1

############ 失败路径：写入超限 ############
echo "" >>"$R"; echo '$ dd if=/dev/zero bs=1M count=2 2>/dev/null | docker exec -i etcd0 etcdctl --endpoints=127.0.0.1:2379 put /too/big   # 2MB：客户端上限' >>"$R"
dd if=/dev/zero bs=1M count=2 2>/dev/null | docker exec -i etcd0 etcdctl --endpoints=127.0.0.1:2379 put /too/big >>"$R" 2>&1
echo "" >>"$R"; echo '$ dd if=/dev/zero bs=1024 count=1600 2>/dev/null | docker exec -i etcd0 etcdctl --endpoints=127.0.0.1:2379 put /too/big   # 1.6MB：服务端上限' >>"$R"
dd if=/dev/zero bs=1024 count=1600 2>/dev/null | docker exec -i etcd0 etcdctl --endpoints=127.0.0.1:2379 put /too/big >>"$R" 2>&1

echo "" >>"$R"
echo "SCRIPT-DONE" >> "$R"
echo "完成，输出在 $R；退场请跑 ./teardown.sh"
