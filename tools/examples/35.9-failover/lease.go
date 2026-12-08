package main

import "fmt"

// 全部时间单位：毫秒。所有数字都是固定输入，重跑逐字一致。
const (
	partitionAt = 2500 // 网络分区发生时刻；最后一次续租成功在 2000
	probeEvery  = 500  // 看门狗探测间隔
	probeFailN  = 3    // 连续失败几次判定失联
	clockSkew   = 800  // 旧主本地时钟比真实慢 800ms
	execDelay   = 250  // 判决后：选主 + 摘流量 + 拉起进程
	clientTTL   = 3000 // 40% 客户端要等本地缓存 TTL 过期才切到新主
	writeQPS    = 100  // 写入速率
	simEnd      = 10000
)

type write struct {
	t     int64
	by    string
	token int64
	ok    bool
}

type simResult struct {
	name        string
	ttl, renew  int64
	fencing     bool
	detectAt    int64
	promoteAt   int64
	oldStopAt   int64
	double      int
	rejected    int
	dblWindow   int64
	switchDelay int64
	writes      []write
}

// storage 只认单调递增的 token：旧主的写入会被拒。
type storage struct{ maxToken int64 }

func (s *storage) apply(w *write) bool {
	if w.token < s.maxToken {
		return false
	}
	s.maxToken = w.token
	return true
}

// simulate 跑一次切换：useLease=false 表示“探测判定失联就切”，不等旧租约。
func simulate(name string, ttl, renew int64, useLease, fencing bool) simResult {
	r := simResult{name: name, ttl: ttl, renew: renew, fencing: fencing}
	r.detectAt = partitionAt + probeEvery*probeFailN
	// 分区前最后一次续租成功：renew 的整数倍时刻
	lastRenew := (partitionAt - 1) / renew * renew
	leaseUntil := lastRenew + ttl
	r.oldStopAt = leaseUntil + clockSkew // 旧主本地时钟慢，按自己的表停写
	if useLease {
		r.promoteAt = leaseUntil + execDelay
	} else {
		r.promoteAt = r.detectAt + execDelay
	}
	r.switchDelay = r.promoteAt - partitionAt

	var st storage
	st.maxToken = 1 // 旧主上任时拿到的 token
	promoted := false

	step := int64(1000 / writeQPS)
	for t := int64(0); t < simEnd; t += step {
		if fencing && t >= r.promoteAt && !promoted {
			st.maxToken = 2 // 上任即领新 token（term 单调递增）
			promoted = true
		}
		w := write{t: t}
		switch {
		case t < r.promoteAt:
			w.by, w.token = "L1", 1
		case t < r.promoteAt+clientTTL && (t/step)%5 < 2:
			w.by, w.token = "L1", 1 // 40% 客户端缓存没过期，仍打旧主
		default:
			w.by, w.token = "L2", 2
		}
		if w.by == "L1" && t >= r.oldStopAt {
			continue // 旧主本地租约到期，自己停写
		}
		switch {
		case w.by == "L1" && !fencing:
			w.ok = true // 存储不校验 token，谁写都收
		default:
			w.ok = st.apply(&w)
		}
		if w.ok && w.by == "L1" && t >= r.promoteAt {
			r.double++
		}
		if !w.ok {
			r.rejected++
		}
		r.writes = append(r.writes, w)
	}

	if r.double > 0 {
		first, last := int64(-1), int64(0)
		for _, w := range r.writes {
			if w.ok && w.by == "L1" && w.t >= r.promoteAt {
				if first < 0 {
					first = w.t
				}
				last = w.t
			}
		}
		r.dblWindow = last - first + step
	}
	return r
}

func (r simResult) renewQPS() int64 { return 1000 / r.renew }

func runLease() {
	fmt.Println("时间线（租约 4000ms / 每 1000ms 续租 / 探测 500ms × 连续 3 次失败 / 时钟慢 800ms）")
	fmt.Printf("  %5dms  最后一次续租成功\n", 2000)
	fmt.Printf("  %5dms  网络分区，旧主续租全部超时\n", int64(partitionAt))
	fmt.Printf("  %5dms  看门狗判定失联（T_detect=%dms）\n", 4000, 4000-partitionAt)
	fmt.Printf("  %5dms  租约到期，新主才被允许上任（T_decide=%dms，从分区算 %dms）\n", 6000, 6000-4000, 6000-2500)
	fmt.Printf("  %5dms  选主+摘流量+拉起完成，新主写 token=2（T_act=%dms）\n", 6250, 250)
	fmt.Printf("  %5dms  旧主本地时钟才认为租约到期（偏差 %dms）\n\n", 6800, clockSkew)

	rows := []simResult{
		simulate("只探测，不等租约", 4000, 1000, false, false),
		simulate("等租约 4000ms，无 fencing", 4000, 1000, true, false),
		simulate("等租约 4000ms + fencing", 4000, 1000, true, true),
		simulate("缩租约 2000ms + fencing", 2000, 500, true, true),
	}
	fmt.Printf("%-26s %10s %8s %10s %12s %10s\n",
		"方案", "新主可写延迟", "双写条数", "旧主被拒", "双写窗口", "续租QPS")
	for _, r := range rows {
		fmt.Printf("%-26s %10s %8d %10d %12s %10d\n",
			r.name, fmt.Sprintf("%dms", r.switchDelay), r.double, r.rejected,
			fmt.Sprintf("%dms", r.dblWindow), r.renewQPS())
	}

	fmt.Println("\n“只探测就切”最危险的那 2 秒，旧主写进去的条目：")
	n := 0
	for _, w := range rows[0].writes {
		if w.by == "L1" && w.ok && w.t >= rows[0].promoteAt {
			fmt.Printf("  t=%5dms  旧主 token=%d  → 存储接受（新主已经对外服务）\n", w.t, w.token)
			n++
			if n >= 4 {
				break
			}
		}
	}
	fmt.Println("\n同样的时间点，加上 fencing 之后：")
	n = 0
	for _, w := range rows[2].writes {
		if w.by == "L1" && !w.ok && w.t >= rows[2].promoteAt {
			fmt.Printf("  t=%5dms  旧主 token=%d  → 存储拒绝（maxToken=2）\n", w.t, w.token)
			n++
			if n >= 4 {
				break
			}
		}
	}

	a := rows[0]
	c := rows[2]
	fmt.Printf("\n检测 %dms 远快于租约 %dms；只探测时的双写窗口 %dms；等租约压到 %dms，fencing 再压到 %dms。\n",
		a.detectAt-partitionAt, int64(6000-partitionAt), a.dblWindow, rows[1].dblWindow, c.dblWindow)
	fmt.Printf("缩短租约到 2000ms：新主可写延迟 %dms → %dms，代价是续租 QPS %d → %d、时钟偏差占 TTL 的比例 %d%% → %d%%。\n",
		rows[1].switchDelay, rows[3].switchDelay, rows[1].renewQPS(), rows[3].renewQPS(),
		100*clockSkew/rows[1].ttl, 100*clockSkew/rows[3].ttl)
	fmt.Printf("被拒写入都是同 %d 条：缩 TTL 同时把“新主可写”和“旧主停写”往前挪了同样的时间，重叠段仍然是时钟偏差 %dms。\n",
		c.rejected, clockSkew)
}
