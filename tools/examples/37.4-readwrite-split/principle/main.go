// 读写分离原理版：用整数毫秒当逻辑时钟，把复制延迟、写后读主窗口、位点等待
// 三件事压缩到一张可手算的表里。不连数据库，go run main.go 即可复跑。
package main

import "fmt"

type store struct {
	name    string
	data    map[string]int64
	arrival map[string]int // 该 key 在从库可见的逻辑时刻
}

func newStore(name string) *store {
	return &store{name: name, data: map[string]int64{}, arrival: map[string]int{}}
}

func (s *store) get(id string, now int) (int64, bool) {
	if s.name == "从库" && now < s.arrival[id] {
		return 0, false // 还没回放到这里：这就是复制延迟
	}
	v, ok := s.data[id]
	return v, ok
}

func write(p, r *store, id string, amount, now, lag int) int {
	p.data[id] = int64(amount)
	r.data[id] = int64(amount) // 从库最终也会有一模一样的值
	r.arrival[id] = now + lag // 但要等到这个时刻才可见
	return r.arrival[id]
}

func read(p, r *store, id string, now, windowEnd int) (string, int64, bool) {
	if now < windowEnd {
		v, ok := p.get(id, now)
		return "主库", v, ok
	}
	v, ok := r.get(id, now)
	return "从库", v, ok
}

func main() {
	primary, replica := newStore("主库"), newStore("从库")

	// 场景 A：延迟 200ms，写后读主窗口 300ms —— 够用
	write(primary, replica, "order-A", 9900, 0, 200)
	v, ok := replica.get("order-A", 0)
	fmt.Printf("A t=0   纯读从库：命中=%v（未命中，用户看到「订单不存在」）\n", ok)
	src, v, _ := read(primary, replica, "order-A", 0, 300)
	fmt.Printf("A t=0   写后读主(窗口300ms)：%s 金额=%d\n", src, v)
	v, ok = replica.get("order-A", 250)
	fmt.Printf("A t=250 窗口内回落从库：命中=%v 金额=%d（200ms 时已追平）\n", ok, v)

	// 场景 B：同样 300ms 窗口，大事务把延迟拉到 1200ms —— 不够用
	target := write(primary, replica, "order-B", 19900, 0, 1200)
	src, _, ok = read(primary, replica, "order-B", 400, 300)
	fmt.Printf("B t=400 窗口已过读从库：%s 命中=%v（数据要到 t=1200 才到）\n", src, ok)

	now := 400
	if target <= now+1000 {
		now = target
		v, ok = replica.get("order-B", now)
		fmt.Printf("B t=%d 位点等待成功：从库命中=%v 金额=%d\n", now, ok, v)
	}
	now = 400
	if target > now+500 {
		v, ok = primary.get("order-B", now+500)
		fmt.Printf("B t=%d 位点等待(500ms)超时：回主库命中=%v 金额=%d\n", now+500, ok, v)
	}
}
