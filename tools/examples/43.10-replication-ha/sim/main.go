package main

import "fmt"

// 三副本（1 主 2 从）在「主写满 500 条、随后宕机」这一刻的算术。
// 只回答三个问题：客户端拿到几条 ack？新主手里有几条？还能不能继续写？
const total = 500

// lagWindow：从站落后多少条就不算「跟得上」。真实 Kafka 用时间
// （replica.lag.time.max.ms）判断，这里换成条数，算得清楚。
const lagWindow = 10

type replica struct {
	id  int // 节点号：1 是主，2、3 是从
	leo int // log end offset：这个副本手里最后一条消息的编号
}

type result struct {
	isr       int  // 写入那一刻的同步副本数
	written   bool // 这次写入有没有被接受
	acked     int  // 客户端拿到 ack 的最后一条的编号
	newLeader int  // 主挂后新主的位点，-1 表示选不出来
	lost      int  // 已 ack 但新主没有的条数
	writable  bool // 故障之后还能不能继续写
}

// simulate 把一组配置翻译成一张账单。
// acksAll 表示生产者设了 acks=all（Kafka 里写 -1 或 all）；
// minISR 是 min.insync.replicas，两者的分工是本题的核心。
func simulate(acksAll bool, minISR, lag int, allowUnclean bool) (r result, note string) {
	leader := replica{1, total}
	f1 := replica{2, total - lag}
	f2 := replica{3, total - lag}

	// 第 1 步：谁算「同步副本」（ISR，in-sync replicas）。主自己永远在内。
	isrSet := []replica{leader}
	for _, rep := range []replica{f1, f2} {
		if leader.leo-rep.leo <= lagWindow {
			isrSet = append(isrSet, rep)
		}
	}
	r.isr = len(isrSet)

	// 第 2 步：这次写入能不能成。
	// acks=all 时，主先看 ISR 够不够 min.insync.replicas；不够就直接拒绝，一条都不写。
	if acksAll && r.isr < minISR {
		r.newLeader = -1
		return r, "拒绝写入：ISR 少于 min.insync.replicas"
	}
	r.written = true
	if acksAll {
		// 要等 ISR 里所有副本都拿到才回 ack，所以已 ack 的位置
		// = ISR 中最落后的那个副本的位置。
		r.acked = isrSet[0].leo
		for _, rep := range isrSet {
			if rep.leo < r.acked {
				r.acked = rep.leo
			}
		}
	} else {
		// acks=1：主写本地就回 ack，从站跟不跟得上与客户端无关。
		r.acked = leader.leo
	}

	// 第 3 步：主宕机，从存活副本里选新主。
	// 默认只允许 ISR 成员当选；允许脏选举（unclean）时，落后的副本也能当主。
	candidates := isrSet[1:] // 主已经死了
	if len(candidates) == 0 && allowUnclean {
		candidates = []replica{f1, f2}
		note = "脏选举：落后的副本当了主"
	}
	if len(candidates) == 0 {
		r.newLeader = -1
		return r, "没有可当主的副本：分区离线"
	}

	r.newLeader = candidates[0].leo
	for _, rep := range candidates {
		if rep.leo > r.newLeader {
			r.newLeader = rep.leo
		}
	}
	r.lost = r.acked - r.newLeader
	if r.lost < 0 {
		r.lost = 0
	}

	// 第 4 步：故障之后还剩几个副本，决定还能不能写。
	r.writable = len(candidates) >= minISR
	return r, note
}

// pad 按终端显示宽度补空格：一个汉字占 2 列，fmt 的 %-6s 会把它当 1 个字符来补。
func pad(s string, width int) string {
	w := 0
	for _, r := range s {
		if r > 0x2e80 {
			w += 2
			continue
		}
		w++
	}
	for ; w < width; w++ {
		s += " "
	}
	return s
}

func main() {
	for _, sc := range []struct {
		name string
		lag  int
		desc string
	}{
		{"场景 A", 3, "两个从站只落后 3 条，都还在同步窗口内"},
		{"场景 B", 50, "两个从站落后 50 条，都已被踢出同步副本"},
	} {
		fmt.Printf("== %s：%s ==\n", sc.name, sc.desc)
		fmt.Println(pad("配置", 26) + pad("ISR", 5) + pad("这次写", 8) + pad("已 ack", 7) +
			pad("新主位点", 10) + pad("丢失", 6) + pad("还能写", 8) + "结论")
		for _, cfg := range []struct {
			name         string
			acksAll      bool
			minISR       int
			allowUnclean bool
		}{
			{"acks=1", false, 2, false},
			{"acks=all + min.insync=2", true, 2, false},
			{"acks=all + min.insync=3", true, 3, false},
			{"acks=1 + 允许脏选举", false, 2, true},
		} {
			r, note := simulate(cfg.acksAll, cfg.minISR, sc.lag, cfg.allowUnclean)
			write, acked, nl, writable := "成功", fmt.Sprint(r.acked), fmt.Sprint(r.newLeader), "能"
			if !r.written {
				write, acked, nl = "拒绝", "—", "—"
			}
			if r.newLeader < 0 {
				nl = "—"
			}
			if !r.writable {
				writable = "不能"
			}
			fmt.Println(pad(cfg.name, 26) + pad(fmt.Sprint(r.isr), 5) + pad(write, 8) +
				pad(acked, 7) + pad(nl, 10) + pad(fmt.Sprint(r.lost), 6) + pad(writable, 8) + note)
		}
		fmt.Println()
	}
}
