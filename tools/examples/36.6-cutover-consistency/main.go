// 原理版：一次主备切换的四种策略，按“旧主仍在接写”的最坏情况建模。
// 输入是假设，不是实测：tps=5000，滞后 20s，检测/决策/提升各 30s，旧主到第 150s 才真正停写。
// 跑法：GO111MODULE=off go run main.go
package main

import "fmt"

const (
	tps     = 5000 // 写入速率：条/秒
	lagSec  = 20   // 异步复制滞后：备库落后主库 20 秒
	detect  = 30   // 发现主库不可用
	decide  = 30   // 决定切换
	promote = 30   // 提升新主 + 应用重连
	oldStop = 150  // 旧主真正停止接写的时刻（分区里客户端还在往它打）
)

const promoteAt = detect + decide + promote // = 90s

type strategy struct {
	name    string
	quorum  bool // 提升前旧主的写是否需要多数派确认（半同步/同步）
	degrade int  // 多数派等不到 ack 时降级为异步的秒数；-1 = 永不降级
	fence   bool // 是否在存储层按 epoch 拒绝旧主
}

type report struct {
	lost, conflict, rejected int // 条数
	window                   int // 双主窗口（秒）
}

// fencingStore 是存储层抽象：只认单调递增的 epoch。
// 旧主拿着 epoch=7，新主被提升时写入 epoch=8，此后旧主的写全部被拒。
type fencingStore struct{ epoch int }

func (s *fencingStore) write(epoch, n int) (ok, rejected int) {
	if epoch < s.epoch {
		return 0, n // 低 epoch 一律不落地：不是"劝它停"，是"让它写不进去"
	}
	return n, 0
}

func run(s strategy) report {
	store := &fencingStore{epoch: 7}
	var lostSec, conflictSec, rejectedSec int

	// 切换开始前就注定的损失：滞后那 20 秒的写已被旧主确认，却从未到达备库
	if !s.quorum {
		lostSec += lagSec
	}

	for t := 0; t < oldStop; t++ {
		if t == promoteAt {
			store.epoch = 8 // 提升动作的一部分：epoch 必须比旧主大
		}

		// ① 存储层 fencing 优先于一切：epoch 落后就写不进去
		if s.fence {
			if _, rej := store.write(7, tps); rej > 0 {
				rejectedSec++
				continue
			}
		}

		// ② 旧主这次写要不要多数派确认
		acked := true
		if s.quorum {
			if s.degrade < 0 {
				acked = false // 严格多数派：分区里永远凑不齐 quorum
			} else if t < s.degrade {
				acked = false // 降级窗口内还在等 ack，客户端超时
			}
		}
		if !acked {
			rejectedSec++
			continue
		}

		// ③ 这次写有没有落到"将要成为新主"的那个节点上
		if !s.quorum || s.degrade >= 0 {
			// 异步，或半同步已降级：旧主本地 commit 就算成功，新主没有这条
			lostSec++
		}

		// ④ 新主已经可写，旧主也写成功 → 双主窗口
		if t >= promoteAt {
			conflictSec++
		}
	}

	return report{
		lost:     lostSec * tps,
		conflict: conflictSec * tps,
		rejected: rejectedSec * tps,
		window:   conflictSec,
	}
}

// pad 按显示宽度补空格：中日韩字符占两列，否则表头一定错位
func pad(s string, w int) string {
	n := 0
	for _, r := range s {
		if r > 0x2E80 {
			n += 2
		} else {
			n++
		}
	}
	for n < w {
		s += " "
		n++
	}
	return s
}

func main() {
	cases := []strategy{
		{"异步复制，无 fencing", false, -1, false},
		{"异步复制 + epoch fencing", false, -1, true},
		{"半同步（严格多数派）", true, -1, false},
		{"半同步（10s 后降级异步）", true, 10, false},
	}

	fmt.Printf("%s %10s %10s %12s %10s\n",
		pad("策略", 26), "丢失条数", "冲突条数", "被拒写条数", "双主窗口")
	for _, c := range cases {
		r := run(c)
		fmt.Printf("%s %10d %10d %12d %8ds\n",
			pad(c.name, 26), r.lost, r.conflict, r.rejected, r.window)
	}

	// 真实 RPO：不是滞后 20s，而是"最后一次复制成功"到"新主可写"之间的全部写入
	fmt.Printf("\n异步复制的真实 RPO = 滞后 %ds + 检测 %ds + 决策 %ds + 提升 %ds = %ds\n",
		lagSec, detect, decide, promote, lagSec+promoteAt)
	fmt.Printf("按 %d TPS 算，这段时间的写入是 %d 条 —— 它们都被旧主确认过\n",
		tps, (lagSec+promoteAt)*tps)
}
