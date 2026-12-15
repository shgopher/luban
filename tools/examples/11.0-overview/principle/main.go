package main

import "fmt"

// 教学模型：数字写死，不读 /proc、不取系统时间、不用随机数，
// 因此本机与远程 go run 的 stdout 逐字一致。它不是任何一台机器的实测值。
const (
	switchUs   = 2  // 一次换人保存/恢复寄存器、栈的直接成本，取 1–3µs 的中值
	warmUs     = 2  // 工作集还留在缓存里时的额外成本
	coldUs     = 20 // 工作集被挤掉后重新取数的额外成本，量级为数十µs
	cacheMiB   = 128
	perWorker  = 4
	requests   = 1000
	minMiB     = 256
	requestMiB = 400
)

// 工作集不超过缓存预算就按「热」算，超过按「冷」算；这是教学判据，不是缓存实测。
func switchCost(workers int) int {
	if workers*perWorker <= cacheMiB {
		return switchUs + warmUs
	}
	return switchUs + coldUs
}

// 分配后剩余低于 min 时，先尝试回收可回收的文件页；收不满就是 OOM。
func reclaim(free, cache int) (after, short, got, gap int, oom bool) {
	after = free - requestMiB
	if after >= minMiB {
		return after, 0, 0, 0, false
	}
	short = minMiB - after
	got = short
	if cache < got {
		got = cache
	}
	gap = short - got
	return after, short, got, gap, gap > 0
}

type path struct {
	name  string
	moves int
	cpu   int
	calls int
}

func main() {
	c16, c1000 := switchCost(16), switchCost(1000)
	fmt.Printf("[1] 调度：%d 次换人——16 worker 每次 %d+%dµs 合计 %dµs；1000 worker 每次 %d+%dµs 合计 %dµs\n",
		requests, switchUs, c16-switchUs, requests*c16, switchUs, c1000-switchUs, requests*c1000)

	aAfter, aShort, aGot, _, aOOM := reclaim(600, 900)
	bAfter, bShort, bGot, bGap, bOOM := reclaim(400, 50)
	fmt.Printf("[2] 内存：申请 %dMiB 后 A 余 %dMiB、B 余 %dMiB，min=%dMiB；A 回收 %dMiB（缺 %dMiB），%s；B 回收 %dMiB（缺 %dMiB），仍差 %dMiB，%s\n",
		requestMiB, aAfter, bAfter, minMiB, aGot, aShort, status(aOOM), bGot, bShort, bGap, status(bOOM))

	paths := []path{{"read+write", 4, 2, 2}, {"sendfile", 3, 1, 1}, {"sendfile+SG", 2, 0, 1}}
	fmt.Print("[3] IO：3×12MiB——")
	for i, p := range paths {
		if i > 0 {
			fmt.Print("；")
		}
		fmt.Printf("%s 搬运 %d 次/CPU 拷 %d 次/%dMiB", p.name, p.moves*3, p.cpu*3, p.cpu*3*12)
	}
	fmt.Println()

	ticks := map[string]int{"us": 40, "sy": 10, "wa": 10, "hi": 2, "si": 6, "st": 2, "idle": 30}
	fmt.Printf("[4] 中断：100 tick 中 us %d / sy %d / wa %d / hi %d / si %d / st %d / idle %d；si %d 指向 NET_RX\n",
		ticks["us"], ticks["sy"], ticks["wa"], ticks["hi"], ticks["si"], ticks["st"], ticks["idle"], ticks["si"])

	stopped := map[int]string{2: "link", 4: "ring", 6: "netfilter", 7: "accept", 9: "netfilter", 10: "recvq"}
	cnt := map[string]int{"link": 0, "ring": 0, "netfilter": 0, "accept": 0, "recvq": 0, "read": 0}
	seen := 0
	for i := 1; i <= 10; i++ {
		where, stoppedHere := stopped[i]
		if where == "link" || where == "ring" {
			cnt[where]++
			continue
		}
		seen++
		if stoppedHere {
			cnt[where]++
			continue
		}
		cnt["read"]++
	}
	fmt.Printf("[5] 网络：10 个包——链路丢 %d、ring 丢 %d、netfilter 丢 %d、accept 丢 %d、未读 %d、读到 %d；tcpdump 可见 %d\n",
		cnt["link"], cnt["ring"], cnt["netfilter"], cnt["accept"], cnt["recvq"], cnt["read"], seen)
}

func status(oom bool) string {
	if oom {
		return "触发 OOM"
	}
	return "不杀进程"
}
