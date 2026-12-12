// 41.7 原理仿真：写入 v2 之后，五个缓存位置各自「旧」多久。
// 用逻辑时钟（相对写入时刻过了几秒）代替真实等待，程序瞬间跑完 601 秒。
package main

import "fmt"

// clock 是「相对写入时刻的秒数」：整个模拟用逻辑时间，不真的 sleep 600 秒。
type clock int

type l1 struct {
	val     string
	expires clock
}

type edge struct {
	name    string
	val     string
	expires clock
}

type origin struct {
	dbVal    string
	l2       string
	l2Expire clock
	l1s      [10]l1
	edges    [2]edge
	dbLoads  int
	l2Hits   int
}

// readAll 模拟「同一瞬间到达一批请求」：先统一判断，再统一回填。
// 若逐个回填，第一个请求就把 L2 填好，后面的会假命中，看不出并发穿透。
func (o *origin) readAll(now clock) (stale int) {
	var miss []int
	for i := range o.l1s {
		if o.l1s[i].val != "" && now < o.l1s[i].expires {
			if o.l1s[i].val != o.dbVal {
				stale++
			}
			continue
		}
		miss = append(miss, i)
	}
	l2Has := o.l2 != "" && now < o.l2Expire // 本瞬间开始时的 L2 状态
	switch {
	case !l2Has && len(miss) > 0:
		o.dbLoads += len(miss) // 并发穿透：每个请求都打到 DB
		o.l2, o.l2Expire = o.dbVal, now+3600
	case l2Has:
		o.l2Hits += len(miss)
	}
	v := o.l2
	for _, i := range miss {
		o.l1s[i] = l1{val: v, expires: now + 5} // 回填 L1，TTL 5s
	}
	return stale
}

// readOne 是「一个请求」的路径：L1 -> L2 -> DB。
func (o *origin) readOne(i int, now clock) string {
	if o.l1s[i].val != "" && now < o.l1s[i].expires {
		return o.l1s[i].val
	}
	if o.l2 != "" && now < o.l2Expire {
		o.l2Hits++
		o.l1s[i] = l1{val: o.l2, expires: now + 5}
		return o.l2
	}
	o.dbLoads++
	o.l2, o.l2Expire = o.dbVal, now+3600
	o.l1s[i] = l1{val: o.l2, expires: now + 5}
	return o.l2
}

func (o *origin) readEdge(e int, now clock, via int) string {
	if o.edges[e].val != "" && now < o.edges[e].expires {
		return o.edges[e].val
	}
	v := o.readOne(via, now) // CDN 未命中 -> 回源
	o.edges[e] = edge{name: o.edges[e].name, val: v, expires: now + 600}
	return v
}

func main() {
	o := &origin{dbVal: "v2", l2: "v1", l2Expire: 300}
	for i := range o.l1s {
		o.l1s[i] = l1{val: "v1", expires: 5}
	}
	o.edges[0] = edge{name: "边缘A", val: "v1", expires: 600}
	o.edges[1] = edge{name: "边缘B", val: "v1", expires: 600}

	// ===== t=0 写入 v2 =====
	// ① 更新 DB（dbVal 已是 v2）② 删 L2 ③ 广播删 L1（10 个实例只到达 8 个）
	// ④ purge CDN：边缘A 成功，边缘B 失败（val 还是 v1，expires 还是 600）
	o.l2 = ""
	for i := 0; i < 8; i++ {
		o.l1s[i] = l1{}
	}
	o.edges[0] = edge{name: "边缘A"}

	fmt.Println("t=0 写入 v2：删 L2、广播删 L1（10 个实例只收到 8 个）、purge CDN（边缘B 失败）")
	for _, t := range []clock{1, 6, 601} {
		o.dbLoads, o.l2Hits = 0, 0
		stale := o.readAll(t) // 10 个实例各来一个请求
		edgeStale := 0
		for e := 0; e < 2; e++ {
			if o.readEdge(e, t, e) == "v1" {
				edgeStale++
			}
		}
		fmt.Printf("  %-7s L1 旧值 %d/10 实例   CDN 旧值 %d/2 边缘   DB 回源 %d 次   L2 命中 %d 次\n",
			fmt.Sprintf("t=%ds", int(t)), stale, edgeStale, o.dbLoads, o.l2Hits)
	}
	fmt.Println("\nL1 的 TTL 只有 5s：t=6s 时所有实例都已拿到 v2；")
	fmt.Println("边缘B 的 purge 失败、TTL 600s：它后面的用户 10 分钟内读到的还是 v1。")
}
