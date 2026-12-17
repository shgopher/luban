set -u
MODE=zombie /work/life >/tmp/out 2>&1 &
p=$!
sleep 0.5
echo "== parent_alive =="
ps -o pid,ppid,stat,comm -p $p
echo "== zombie_child =="
cat /tmp/out
c=$(awk -F= '/child_pid/{print $2}' /tmp/out)
ps -o pid,ppid,stat,comm -p $c
sleep 3.5
echo "== after_parent_wait =="
ps -o pid,ppid,stat,comm -p $c || echo "child_gone"
wait $p
echo "== signal_term =="
MODE=term /work/life >/tmp/term.out 2>&1 &
p=$!
sleep 0.3
kill -TERM $p
wait $p; echo "term_exit=$?"
cat /tmp/term.out
echo "== signal_kill =="
MODE=ignore /work/life >/tmp/ign.out 2>&1 &
p=$!
sleep 0.3
kill -TERM $p
sleep 0.2
if kill -0 $p 2>/dev/null; then echo "alive_after_TERM=yes"; else echo "alive_after_TERM=no"; fi
kill -KILL $p
wait $p; echo "kill_exit=$?"
cat /tmp/ign.out
echo "== process_group =="
setsid sleep 30 &
p=$!
sleep 0.2
ps -o pid,ppid,pgid,sid,comm -p $p
kill $p
echo "== orphan =="
sh -c 'sleep 30 & echo orphan_pid=$!; exit' >/tmp/orphan.out
sleep 0.3
cat /tmp/orphan.out
o=$(awk -F= '/orphan_pid/{print $2}' /tmp/orphan.out)
ps -o pid,ppid,pgid,sid,comm -p $o
kill $o
