// 25.2 原理版：一条版本链 + 快照点，手算 RC / RR 的可见性。无需数据库。
package main

import "fmt"

type version struct {
	value, ts int
	txn       string
}

var chain = []version{{1, 0, "基线"}, {2, 5, "T1"}, {3, 8, "T2"}}

// visible 取提交时刻不超过快照点的最后一版；未提交的写不在链上。
func visible(s int) version {
	got := chain[0]
	for _, v := range chain {
		if v.ts <= s {
			got = v
		}
	}
	return got
}

func main() {
	for i, v := range chain {
		fmt.Printf("v%d 值=%d 提交=%d 事务=%s\n", i+1, v.value, v.ts, v.txn)
	}
	fmt.Printf("写事务当前读：T1@2=%d，T2@6=%d\n", visible(2).value, visible(6).value)
	type read struct {
		txn   string
		start int
		ticks []int
	}
	for _, r := range []read{{"T3", 3, []int{4, 6, 9}}, {"T5", 6, []int{7, 9}}} {
		for _, t := range r.ticks {
			fmt.Printf("%s@%d RC=%d(快照=%d) RR=%d(快照=%d)\n",
				r.txn, t, visible(t).value, t, visible(r.start).value, r.start)
		}
	}
	rc := []int{}
	for _, t := range []int{4, 6, 9} {
		v := visible(t).value
		if len(rc) == 0 || rc[len(rc)-1] != v {
			rc = append(rc, v)
		}
	}
	fmt.Printf("T3 一个事务看到的值：RC=%v RR=[%d]\n", rc, visible(3).value)
	if len(rc) != 3 || visible(3).value != 1 || visible(9).value != 3 {
		panic("断言失败")
	}
}
