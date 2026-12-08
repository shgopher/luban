package main

import "fmt"

// ---------- ③ 资源配额（租户隔离） ----------
//
// 一个服务总能力 100 QPS，两个租户：大户 A 每秒 1000 个请求，小户 B 每秒 10 个。
// 共享：先到先服务，所有请求进同一个队列，客户端等 1s 没结果就放弃。
// 配额：A 每秒最多 90 个、B 每秒最多 10 个，超出配额立即拒绝，不排队。

const (
	qSimEnd    = 5_000_000 // 仿真 5s
	qTimeout   = 1_000_000 // 客户端 1s 超时
	qSharedSvc = 10_000    // 共享：单服务台，10ms/个 = 100 QPS
	qASvc      = 11_111    // 配额：A 的 90 QPS，约 11.1ms/个
	qBSvc      = 100_000   // 配额：B 的 10 QPS，100ms/个
	qAQuota    = 90        // A 每秒 90 个
	qBQuota    = 10        // B 每秒 10 个
)

type tenantStat struct {
	arrived, ok, rejected int
	maxWait               int64
}

// serve 把一个已受理的请求放到服务台上；wait 超过客户端超时记为失败。
func serve(t int64, next *int64, svc int64, st *tenantStat) {
	st.arrived++
	start := t
	if *next > start {
		start = *next
	}
	*next = start + svc
	wait := start - t
	if wait > st.maxWait {
		st.maxWait = wait
	}
	if wait <= qTimeout {
		st.ok++
	}
}

// simulateQuota 返回 A、B 两个租户的结果。shared=true 时两个租户抢同一个服务台。
func simulateQuota(shared bool) (a, b tenantStat) {
	var sharedNext, aNext, bNext int64
	var aCount, bCount int

	for t := int64(0); t < qSimEnd; t += 1000 { // 每 1ms 一个大户请求
		if t%1_000_000 == 0 { // 每秒重置一次配额
			aCount, bCount = 0, 0
		}
		if shared {
			serve(t, &sharedNext, qSharedSvc, &a)
		} else if aCount < qAQuota {
			aCount++
			serve(t, &aNext, qASvc, &a)
		} else {
			a.arrived++
			a.rejected++ // 超出配额：立即失败，不进队列
		}
		if t%100_000 == 0 { // 每 100ms 一个小户请求（10 QPS）
			if shared {
				serve(t, &sharedNext, qSharedSvc, &b)
			} else if bCount < qBQuota {
				bCount++
				serve(t, &bNext, qBSvc, &b)
			} else {
				b.arrived++
				b.rejected++
			}
		}
	}
	return a, b
}

func quotaLine(name string, a, b tenantStat) string {
	pct := func(ok, all int) float64 {
		if all == 0 {
			return 0
		}
		return 100 * float64(ok) / float64(all)
	}
	return fmt.Sprintf("%-20s A 成功 %3d/%d（%5.1f%%）拒绝 %4d  B 成功 %2d/%d（%5.1f%%）拒绝 %d  B 最长等待 %dms",
		name, a.ok, a.arrived, pct(a.ok, a.arrived), a.rejected,
		b.ok, b.arrived, pct(b.ok, b.arrived), b.rejected, b.maxWait/1000)
}

func runQuota() {
	fmt.Println("场景：服务能力 100 QPS；大户 A 1000 QPS，小户 B 10 QPS；客户端 1s 超时")
	sharedA, sharedB := simulateQuota(true)
	isoA, isoB := simulateQuota(false)
	fmt.Println()
	fmt.Println(quotaLine("共享（先到先服务）", sharedA, sharedB))
	fmt.Println(quotaLine("配额 90/10（超出即拒）", isoA, isoB))
}
