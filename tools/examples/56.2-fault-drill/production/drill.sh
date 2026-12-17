#!/usr/bin/env bash
# drill.sh <cr.yaml> [观察秒数] [等待失败的最大秒数]
# 在 order-svc 上跑一次演练：注入 CR -> 探到第一个非 200（发现）-> 确认真的注入 ->
# 观察窗口内若服务自己恢复（自愈）就记下自愈时间 -> 窗口结束由指挥中止（删除 CR）->
# 若此时还没恢复，再探到第一个 200 记为人工恢复时间。
set -u
CR="$1"; SOAK="${2:-20}"; WAIT_FAIL="${3:-15}"
URL="${DRILL_URL:-http://127.0.0.1:30080}"
now() { perl -MTime::HiRes=time -e 'printf "%.2f", time'; }
code() { curl -s -o /dev/null -w '%{http_code}' --max-time 1 "$URL" || true; }
cond() {
  kubectl -n drill get podchaos -o jsonpath='{range .items[*]}{.metadata.name}{" Selected="}{.status.conditions[?(@.type=="Selected")].status}{" AllInjected="}{.status.conditions[?(@.type=="AllInjected")].status}{"\n"}{end}' 2>/dev/null | head -1
}

# 0) 演练前确认稳态：连续 3 次 200 才算基线正常
for _ in 1 2 3; do
  c=$(code)
  [ "$c" = "200" ] || { echo "基线不稳：HTTP $c，本次不计分"; exit 1; }
  sleep 0.2
done
echo "基线：3/3 次 HTTP 200"

# 1) 注入后每 100ms 探一次，第一个非 200 就是「故障被观测到」的时刻
t0=$(now)
kubectl apply -f "$CR" >/dev/null
t_detect=""; deadline=$(( $(date +%s) + WAIT_FAIL ))
while [ "$(date +%s)" -le "$deadline" ]; do
  if [ "$(code)" != "200" ]; then t_detect=$(now); break; fi
  sleep 0.1
done
sleep 1.5 # 等控制器把 conditions 写完（刚 apply 完那一下可能还是 False）
echo "CR 状态：$(cond)"

# 2) 等不到失败：不是 PASS，先查是不是根本没注进去（假演练）
if [ -z "$t_detect" ]; then
  echo "注入后 ${WAIT_FAIL}s 内没有观测到失败请求 —— 不要记 PASS，先查 Selected/AllInjected 为什么不是 True"
  kubectl -n drill get podchaos 2>/dev/null | head -3
  kubectl delete -f "$CR" >/dev/null 2>&1
  exit 2
fi
printf 'T+%.2fs 首个非 200 响应（发现）\n' "$(awk "BEGIN{print $t_detect-$t0}")"

# 3) 观察窗口：真实演练里这段时间留给指挥做决定；期间若服务自己回来了，记下自愈时间
t_heal=""; deadline=$(( $(date +%s) + SOAK ))
while [ "$(date +%s)" -le "$deadline" ]; do
  if [ "$(code)" = "200" ]; then t_heal=$(now); break; fi
  sleep 0.1
done
if [ -n "$t_heal" ]; then
  printf 'T+%.2fs 自愈恢复 200（注入→恢复 %.2fs，无人工干预）\n' "$(awk "BEGIN{print $t_heal-$t0}")" "$(awk "BEGIN{print $t_heal-$t0}")"
fi

# 4) 中止：删除 CR 即停注入；若还没恢复，探到第一个 200 记为人工恢复时间
t_abort=$(now)
kubectl delete -f "$CR" >/dev/null
printf 'T+%.2fs 指挥中止：删除 CR\n' "$(awk "BEGIN{print $t_abort-$t0}")"
if [ -z "$t_heal" ]; then
  while [ "$(code)" != "200" ]; do sleep 0.1; done
  t_ok=$(now)
  printf '中止后 %.2fs 恢复 HTTP 200（T+%.2fs）\n' "$(awk "BEGIN{print $t_ok-$t_abort}")" "$(awk "BEGIN{print $t_ok-$t0}")"
fi