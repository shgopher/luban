// 原理版：把滚动窗口、失败发布、revision 三笔账用整数算清楚。
// 不依赖 Kubernetes，go run main.go 即可复现；数字与生产版同一组输入。
package main

import "fmt"

// ceilDiv/floorDiv 对应 K8s 的取整口径：maxSurge 向上，maxUnavailable 向下。
func ceilDiv(a, p int) int { return (a + p - 1) / p }
func floorDiv(a, p int) int { return a / p }

func main() {
	type cas struct {
		replicas, surgePct, unavailPct int
	}
	for _, c := range []cas{{6, 25, 25}, {3, 25, 25}, {10, 10, 0}} {
		surge := ceilDiv(c.replicas*c.surgePct, 100)
		unavail := floorDiv(c.replicas*c.unavailPct, 100)
		fmt.Printf("replicas=%d surgePct=%d%% unavailPct=%d%% => surge=%d unavail=%d upper=%d lower=%d\n",
			c.replicas, c.surgePct, c.unavailPct, surge, unavail, c.replicas+surge, c.replicas-unavail)
	}

	// 失败发布：新 Pod 全不 Ready，旧 RS 不能缩到低于 lower。
	desired, surge, lower := 3, 1, 3
	fmt.Printf("bad image => newRS=%d/%d Ready, oldRS=%d/%d Ready, total=%d (desired=%d)\n",
		surge, 0, lower, lower, surge+lower, desired)

	// revision：和生产版同一串操作；pause 期间改模板也记一条，resume 的滚动再记一条。
	rev := 1
	fmt.Printf("create => revision=%d\n", rev)
	rev++
	fmt.Printf("set image => revision=%d\n", rev)
	rev++
	fmt.Printf("bad tag => revision=%d\n", rev)
	rev++ // undo 是一次新的 PATCH，不是回到 2
	fmt.Printf("undo --to-revision=2 => revision=%d (not 2)\n", rev)
	rev += 2 // pause 期间三次 set 记一条 revision，resume 的滚动再记一条；RS 只多一个
	fmt.Printf("pause + 3x set + resume => revision=%d (two records, one new RS)\n", rev)

}
