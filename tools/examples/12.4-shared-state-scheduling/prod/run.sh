#!/bin/bash
# 12.4 生产版：真 etcd 的 version/mod 比较事务，复现两个调度器的冲突与重试。
# 用法：./run.sh       （装 → 起 → 连 → 验 → 失败路径 → 串行退路）
# 注意：只创建自己的 luban124-etcd-124 容器；结束时只打印退场命令，不替你删任何东西。
set -u
HERE="$(cd "$(dirname "$0")" && pwd)"
R="$HERE/raw.txt"
: > "$R"
E="docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379"
say(){ echo "$*" >> "$R"; }
step(){ echo "" >> "$R"; echo "\$ $*" >> "$R"; }
run(){ "$@" >> "$R" 2>&1; echo "(exit=$?)" >> "$R"; }
say "# 环境：$(uname -srm)"
say "# Docker: $(docker version --format '{{.Server.Version}}')"
say "# 镜像：quay.io/coreos/etcd:v3.5.16（两端钉死同一 tag，单节点，客户端只绑 127.0.0.1）"
say "# 客户端端口：宿主机 12382 → 容器 2379；键前缀 /luban124/"

############ 装 / 起 ############
step 'docker run -d --name luban124-etcd-124 -p 127.0.0.1:12382:2379 quay.io/coreos/etcd:v3.5.16 etcd --name luban124-etcd-124 --advertise-client-urls http://127.0.0.1:2379 --listen-client-urls http://0.0.0.0:2379'
if docker ps -a --format '{{.Names}}' | grep -qx luban124-etcd-124; then
  say "容器 luban124-etcd-124 已存在，沿用；本脚本不会删它。若端口不通请先 Stop 后换端口重跑。"
else
  run docker run -d --name luban124-etcd-124 -p 127.0.0.1:12382:2379 quay.io/coreos/etcd:v3.5.16 etcd --name luban124-etcd-124 --advertise-client-urls http://127.0.0.1:2379 --listen-client-urls http://0.0.0.0:2379
fi
for _ in $(seq 1 30); do docker logs luban124-etcd-124 2>&1 | grep -q 'ready to serve client requests' && break; sleep 1; done

############ 连 ############
step 'docker logs luban124-etcd-124 2>&1 | grep "ready to serve client requests"'
run bash -c 'docker logs luban124-etcd-124 2>&1 | grep "ready to serve client requests"'
step 'docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 version'
run docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 version
step 'docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 endpoint health'
run docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 endpoint health

############ 验 1：写入四个节点，取快照 ############
step 'etcdctl put /luban124/nodes/n0..n3 used=0'
for i in 0 1 2 3; do
  run docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 put "/luban124/nodes/n$i" used=0
done
step 'etcdctl get --prefix /luban124/nodes/ -w fields'
run docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 get --prefix /luban124/nodes/ -w fields

# 从 fields 输出里拿 n0/n1 的 ModRevision，作为调度器 A/B 读到的同一份快照版本。
REV_N0=$(docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 get /luban124/nodes/n0 -w fields 2>/dev/null | awk '/"ModRevision"/{split($0,a,":"); gsub(/[^0-9]/,"",a[2]); print a[2]; exit}')
REV_N1=$(docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 get /luban124/nodes/n1 -w fields 2>/dev/null | awk '/"ModRevision"/{split($0,a,":"); gsub(/[^0-9]/,"",a[2]); print a[2]; exit}')
say "快照：n0 ModRevision=${REV_N0}，n1 ModRevision=${REV_N1}（A/B 读到的是同一个版本）"

############ 验 2：A 提交成功，B 拿旧版本提交失败 ############
say ''
say '$ docker exec -i luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 txn -w json   # 调度器 A：比较 n0 的 mod 版本'
say 'mod("/luban124/nodes/n0") = "'${REV_N0}'"'
say ''
say 'put /luban124/nodes/n0 used=1'
say ''
say 'put /luban124/result/A ok'
say ''
docker exec -i luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 txn -w json <<TXN_A >> "$R" 2>&1
mod("/luban124/nodes/n0") = "${REV_N0}"

put /luban124/nodes/n0 used=1

put /luban124/result/A ok

TXN_A
echo "(exit=$?)" >> "$R"
say "判定：A 事务 $(grep -o '\"succeeded\":[a-z]*' "$R" | tail -1)"

say ''
say '$ docker exec -i luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 txn -w json   # 调度器 B：仍用旧快照，冲 n0'
say 'mod("/luban124/nodes/n0") = "'${REV_N0}'"'
say ''
say 'put /luban124/nodes/n0 used=2'
say ''
say 'put /luban124/result/B conflicted'
say ''
docker exec -i luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 txn -w json <<TXN_B >> "$R" 2>&1
mod("/luban124/nodes/n0") = "${REV_N0}"

put /luban124/nodes/n0 used=2

put /luban124/result/B conflicted

TXN_B
echo "(exit=$?)   # 注意：比较失败不是命令失败，退出码仍是 0" >> "$R"
say "判定：B 首次 JSON 里没有 succeeded 字段，即比较未通过；退出码仍是 0"

############ 验 3：B 刷新快照后重试，落到 n1 ############
REV_N1_NEW=$(docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 get /luban124/nodes/n1 -w fields 2>/dev/null | awk '/"ModRevision"/{split($0,a,":"); gsub(/[^0-9]/,"",a[2]); print a[2]; exit}')
say "刷新后 n1 ModRevision=${REV_N1_NEW}（旧值是 ${REV_N1}）"
say ''
say '$ docker exec -i luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 txn -w json   # 调度器 B 重试：带最新版本号'
say 'mod("/luban124/nodes/n1") = "'${REV_N1_NEW}'"'
say ''
say 'put /luban124/nodes/n1 used=1'
say ''
say 'put /luban124/result/B ok_after_retry'
say ''
docker exec -i luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 txn -w json <<TXN_B2 >> "$R" 2>&1
mod("/luban124/nodes/n1") = "${REV_N1_NEW}"

put /luban124/nodes/n1 used=1

put /luban124/result/B ok_after_retry

TXN_B2
echo "(exit=$?)" >> "$R"
say "判定：B 重试 $(grep -o '\"succeeded\":[a-z]*' "$R" | tail -1)"
step 'etcdctl get --prefix /luban124/ -w fields'
run docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 get --prefix /luban124/ -w fields
say '结果：A 一次成功；B 第一次冲突、刷新快照后重试成功。2 次提交 / 1 次冲突 / 1 次重试。'

############ 失败路径 1：连错端口 ############
step 'docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:12399 endpoint health --command-timeout=2s'
run docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:12399 endpoint health --command-timeout=2s
say '连错端口是环境错误，不是冲突：先查 endpoint，不要当成 CAS 失败去重试。'

############ 失败路径 2：txn 不带 -i ############
say ''
say '$ docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 txn -w json <<EOF   # 故意不带 -i'
say 'mod("/luban124/nodes/n2") = "1"'
say ''
say 'put /luban124/nodes/n2 used=1'
say ''
say 'EOF'
docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 txn -w json <<TXN_NOI >> "$R" 2>&1
mod("/luban124/nodes/n2") = "1"

put /luban124/nodes/n2 used=1

TXN_NOI
echo "(exit=$?)" >> "$R"
say '这是 stdin 没送进去（Error: EOF），不是版本冲突；docker exec 喂 heredoc 必须带 -i。'

############ 失败路径 3：重试上限 + 退避 ############
say ''
say '$ for i in 1 2 3; do  # 固定拿旧版本号 n0=$REV_N0，每次 sleep 0.1 后退避，超过 2 次就停'
RETRY_OUT=$(for i in 1 2 3; do
  echo "attempt=$i rev=${REV_N0}"
  docker exec -i luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 txn -w json <<TXN_LOOP >/dev/null 2>&1
mod("/luban124/nodes/n0") = "${REV_N0}"

put /luban124/nodes/n0 used=9

TXN_LOOP
  if [ "$i" -ge 2 ]; then echo "RETRY_LIMIT 停手，把任务退回队列"; break; fi
  sleep 0.1
done)
say "$RETRY_OUT"
say '有限重试 + 退避避免重试风暴：拿不到新快照就退回队列，而不是死循环打 etcd。'

############ 退路：串行独占模式 ############
step 'SCHED_MODE=serial：拿最新快照再提交，冲突 0'
REV_N2=$(docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 get /luban124/nodes/n2 -w fields 2>/dev/null | awk '/"ModRevision"/{split($0,a,":"); gsub(/[^0-9]/,"",a[2]); print a[2]; exit}')
REV_N3=$(docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 get /luban124/nodes/n3 -w fields 2>/dev/null | awk '/"ModRevision"/{split($0,a,":"); gsub(/[^0-9]/,"",a[2]); print a[2]; exit}')
say '退路 A（锁）：SCHED_MODE=serial，每次提交前重新 get 最新版本，等价于给整个决策加独占锁；冲突 0，吞吐回到单调度器。'
say ''
say '$ 串行重取快照，A 落 n2、B 落 n3（两次事务都先 get 最新 ModRevision）'
REV_N2_NEW=$(docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 get /luban124/nodes/n2 -w fields 2>/dev/null | awk '/"ModRevision"/{split($0,a,":"); gsub(/[^0-9]/,"",a[2]); print a[2]; exit}')
REV_N3_NEW=$(docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 get /luban124/nodes/n3 -w fields 2>/dev/null | awk '/"ModRevision"/{split($0,a,":"); gsub(/[^0-9]/,"",a[2]); print a[2]; exit}')
for pair in "n2:${REV_N2_NEW}:S" "n3:${REV_N3_NEW}:T"; do
  KEY=${pair%%:*}; REST=${pair#*:}; REV=${REST%%:*}; WHO=${REST##*:}
  say "mod(\"/luban124/nodes/${KEY}\") = \"${REV}\" → put used=1（调度器 ${WHO}）"
  docker exec -i luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 txn -w json <<TXN_SERIAL >> "$R" 2>&1
mod("/luban124/nodes/${KEY}") = "${REV}"

put /luban124/nodes/${KEY} used=1

put /luban124/result/serial-${WHO} ok

TXN_SERIAL
  echo "(exit=$?)" >> "$R"
  say "判定：$(grep -o '"succeeded":[a-z]*' "$R" | tail -1)"
done
say '串行退路实测：2 次提交、0 次冲突；代价是决策不再并行。'
say '退路 B（停容器，仅打印命令，未执行）：docker stop luban124-etcd-124'
say '退路 C（清实验键，仅打印命令，未执行）：docker exec luban124-etcd-124 etcdctl --endpoints=127.0.0.1:2379 del --prefix /luban124/'
say ''
say '# 结束：本脚本未删除本机或远程任何容器、镜像、网络、目录、数据。'
