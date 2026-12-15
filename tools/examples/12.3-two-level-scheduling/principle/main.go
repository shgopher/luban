// 12.3 两层调度 · 原理版：offer 过期导致浪费的最小模拟
//
// 模型：allocator 把集群切成 offer（资源报价）发给框架；框架在 TTL 内
// 决策就锁定资源、启动任务，超过 TTL 还没决策，offer 就过期、资源被回收。
// 所有数字由整数规则算出，固定输入，任何机器 go run 输出逐字一致。
package main

import "fmt"

const (
	coresPer = 8 // 每个 offer 带 8 核
	total    = 2000
)

// decision 返回某框架处理一个 offer 的固有决策耗时（轮），规则确定：
// 每 100 个 offer 里有 7 个"慢框架"（耗时 6 轮），其余 93 个是快框架（耗时 1 轮）。
// 注意耗时是框架的属性，与 TTL 无关——TTL 是我们可调的 offer 有效期。
func decision(i int) int {
	if i%100 < 7 {
		return 6
	}
	return 1
}

// simulate 返回在给定 TTL 下：命中数、过期数、过期前被 offer 占住的核·轮。
func simulate(ttl int) (hit, expired, wastedCoreRounds int) {
	for i := 0; i < total; i++ {
		if decision(i) > ttl {
			expired++
			wastedCoreRounds += ttl * coresPer // 过期前这批资源一直挂在 offer 上
		} else {
			hit++
		}
	}
	return
}

func main() {
	fmt.Println("TTL  命中   过期   过期率  浪费(核·轮)")
	for _, ttl := range []int{5, 6} {
		hit, expired, wasted := simulate(ttl)
		fmt.Printf("%d    %d   %d     %.1f%%   %d\n",
			ttl, hit, expired, float64(expired)/total*100, wasted)
	}
}
