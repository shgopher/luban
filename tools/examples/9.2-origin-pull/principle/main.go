// 同一瞬间 12 个请求打向同一个 URL；用批次快照模拟，避免调度让数字漂移。
package main
import "fmt"
type cache struct { body string; fresh bool } // body 非空 = 有旧副本
func burst(c cache, lock, ok bool) (origin, stale, failed int) {
	if c.fresh { return 0, 0, 0 }
	if lock {
		origin = 1
		if ok { return }
		if c.body != "" { return origin, 12, 0 } // stale-if-error
		return origin, 0, 12
	}
	for i := 0; i < 12; i++ {
		origin++
		if !ok && c.body == "" { failed++ }
	}
	return
}
func main() {
	cases := []struct { name string; c cache; lock, ok bool }{
		{"A 不合并/源站正常", cache{}, false, true},
		{"B 合并/源站正常", cache{}, true, true},
		{"C 合并/源站故障+旧副本", cache{body: "v1"}, true, false},
		{"D 合并/源站故障+无副本", cache{}, true, false},
	}
	for _, x := range cases {
		o, s, f := burst(x.c, x.lock, x.ok)
		fmt.Printf("%s → 回源=%d 旧副本=%d 失败=%d 回源率=%.1f%%\n", x.name, o, s, f, float64(o)/12*100)
	}
}
