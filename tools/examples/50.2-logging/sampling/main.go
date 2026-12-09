// sampling：10000 个请求，比较四种采样策略留下的“错误证据”。
// 全部用确定性哈希，同一份代码跑两次结果一致，方便正文引用。
package main

import (
	"fmt"
	"hash/fnv"
)

const (
	total     = 10000
	sysErr    = 10   // 真正的系统错误（0.1%）
	bizReject = 3000 // 业务拒绝：库存不足，正常业务（30%）
	mod       = 1000 // 采样分母：hash % 1000 < 10 即 1%
	keepBelow = 10
)

func main() {
	rows := []struct {
		name string
		keep func(i int) bool
	}{
		// A1：级别采样，但“库存不足”按错误的方式打成了 ERROR → 3000 条噪音全留
		{"A1 级别（业务拒绝误打 ERROR）", func(i int) bool {
			if i < sysErr || (i >= sysErr && i < sysErr+bizReject) {
				return true
			}
			return hashKeep(traceID(i))
		}},
		// A2：级别采样，业务拒绝走 INFO + reason → 系统错误全留，INFO 只留 1%
		{"A2 级别（业务拒绝 INFO + reason）", func(i int) bool {
			if i < sysErr {
				return true
			}
			return hashKeep(traceID(i))
		}},
		// B：不看级别，全部按 trace_id 均匀 1%
		{"B  均匀 1%（不看级别）", func(i int) bool { return hashKeep(traceID(i)) }},
		// C：按 key。大租户 t_42（每 100 个请求 1 个）全留，其余 1%
		{"C  按 key（t_42 全留，其余 1%）", func(i int) bool {
			if i%100 == 0 {
				return true
			}
			return hashKeep(traceID(i))
		}},
	}

	fmt.Printf("请求总数 %d：系统错误 %d（0.1%%），业务拒绝 %d（30%%），成功 %d\n\n",
		total, sysErr, bizReject, total-sysErr-bizReject)
	fmt.Printf("%-38s %10s %12s %12s\n", "策略", "保留条数", "其中系统错误", "日志算出的错误率")
	for _, r := range rows {
		kept, errKept := 0, 0
		for i := 0; i < total; i++ {
			if r.keep(i) {
				kept++
				if i < sysErr {
					errKept++
				}
			}
		}
		rate := 0.0
		if kept > 0 {
			rate = float64(errKept) / float64(kept) * 100
		}
		fmt.Printf("%-38s %10d %12d %11.2f%%\n", r.name, kept, errKept, rate)
	}
}

func traceID(i int) string {
	return fmt.Sprintf("4bf92f3577b34da6a3ce929d0%08x", i)
}

func hashKeep(id string) bool {
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	return int(h.Sum32()%mod) < keepBelow
}
