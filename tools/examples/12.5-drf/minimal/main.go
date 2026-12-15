// 12.5 原理版最小实现：12 核 / 24 GiB，A(1,4) B(3,1) C(2,2)，只跑 DRF 分配。
package main

import "fmt"

type res struct{ cpu, mem int }

var capRes = res{12, 24}

func (r res) plus(o res) res { return res{r.cpu + o.cpu, r.mem + o.mem} }
func (r res) fits(c res) bool { return r.cpu <= c.cpu && r.mem <= c.mem }
func (r res) share() float64 {
	s := float64(r.cpu) / float64(capRes.cpu)
	if m := float64(r.mem) / float64(capRes.mem); m > s {
		s = m
	}
	return s
}

func main() {
	names := []string{"A", "B", "C"}
	shapes := []res{{1, 4}, {3, 1}, {2, 2}}
	used := []res{{}, {}, {}}
	total := res{}
	for step := 1; step <= 100; step++ {
		pick := -1
		for i, t := range shapes {
			if !total.plus(t).fits(capRes) {
				continue
			}
			if pick < 0 || used[i].share() < used[pick].share() {
				pick = i
			}
		}
		if pick < 0 {
			break
		}
		before := used[pick].share()
		used[pick] = used[pick].plus(shapes[pick])
		total = total.plus(shapes[pick])
		fmt.Printf("第 %d 步 选中 %s  d %.3f→%.3f  累计 (%d核,%dG)\n",
			step, names[pick], before, used[pick].share(), used[pick].cpu, used[pick].mem)
	}
	fmt.Printf("终局：")
	for i := range names {
		fmt.Printf(" %s d=%.3f", names[i], used[i].share())
	}
	fmt.Printf("  合计 (%d核,%dG)\n", total.cpu, total.mem)
}
