// 第九篇 · 技术 · 应用层之二：领域架构 · 篇概论：三把尺子。
// 只用 Go 标准库：输入写死在程序里，不读文件、不联网、不取系统时间。
// 数字取自 65–73 章概论与各章原理版的真实回显；时区用内嵌 tzdata，结果与本机时区无关。
package main

import (
	"fmt"
	"math"
	"time"
	_ "time/tzdata"
)

func main() {
	fmt.Println("第 9 篇 领域架构 · 三把尺子（与 65–73 各章概论同一组输入）")
	fmt.Println()
	fmt.Println("【边界账】")
	boundary()
	fmt.Println()
	fmt.Println("【预算账】")
	budget()
	fmt.Println()
	fmt.Println("【对账账】")
	reconcile()
}

// 边界账：谁和谁必须分开，切错会波及谁。
func boundary() {
	// 65：隔离形态决定爆炸半径；灰度单元决定会不会把一家租户切成两半。
	tenants, usersPer := 200, 40
	total := tenants * usersPer
	byUserV2, byTenantV2 := 790, 800
	splitByUser, splitByTenant := 198, 0
	fmt.Printf("隔离：共享表漏 WHERE tenant_id → 3000 家；独立库漏同一个条件 → 1 家（差 3000 倍）\n")
	fmt.Printf("灰度单元：%d 租户 × %d 用户 = %d；按用户切 v2 %d/%d=%.1f%%、被切开 %d/%d；按租户切 v2 %d/%d=%.1f%%、被切开 %d/%d\n",
		tenants, usersPer, total,
		byUserV2, total, float64(byUserV2)/float64(total)*100, splitByUser, tenants,
		byTenantV2, total, float64(byTenantV2)/float64(total)*100, splitByTenant, tenants)

	// 71：坐标系是一条不能混的边界：平面合成与球面结果差 0.2%，却足以把门口判成 537 米外。
	east, north, sphere := 519.99, 142.21, 537.88
	planar := math.Hypot(east, north)
	fmt.Printf("坐标边界：东 %.2f + 北 %.2f → 平面合成 %.2f m（球面 %.2f m，多算 %.1f%%）；%.2f > 500 m 围栏 → 判不在；平面 950 m 圈选漏 8/8 → 球面中 8/8\n",
		east, north, planar, sphere, (planar-sphere)/sphere*100, sphere)

	// 72：同一句字面量在不同时区落成三个瞬时；夏令时切换日一天不是 24 小时。
	ny, _ := time.LoadLocation("America/New_York")
	sh, _ := time.LoadLocation("Asia/Shanghai")
	local := func(loc *time.Location) string {
		return time.Date(2026, 1, 15, 9, 0, 0, 0, loc).UTC().Format("15:04Z")
	}
	dayHours := func(y int, m time.Month, d int, loc *time.Location) float64 {
		a := time.Date(y, m, d, 0, 0, 0, 0, loc)
		return a.AddDate(0, 0, 1).Sub(a).Hours()
	}
	fmt.Printf("时区边界：字面量 2026-01-15 09:00:00 → UTC %s / 纽约 %s / 上海 %s；纽约 03-08=%.0f h、11-01=%.0f h\n",
		local(time.UTC), local(ny), local(sh), dayHours(2026, 3, 8, ny), dayHours(2026, 11, 1, ny))

	// 72：金额按 float64 存，1.005 元 × 100 不是 100.5 分；最小单位位数不能靠猜。
	// 用变量而不是常量字面量，避免编译器把 1.005×100 精确折叠成 100.5。
	var price float64 = 1.005
	amount := price * 100
	cents := math.Floor(amount + 0.5)
	fmt.Printf("币种边界：1.005 元 × 100 = %.17f → 按分 half-up = %.0f 分（%.2f 元）；CNY/JPY/KWD 最小单位位数 2/0/3\n",
		amount, cents, cents/100)

	// 73：客户端发出去收不回来，版本只能在共存窗口里活着。
	fmt.Printf("版本边界：4 周发一版、按 N-2 支持 → 共存 %.0f–%.0f 周；旧入口指向已删资源 → 404、bodyTextLen=0\n", 4.0*2, 4.0*3)
}

// 预算账：每个领域最先被耗尽的那笔资源，乘上规模是多少。
func budget() {
	// 66：连接是存量，消息是流量。
	perConn4K, perConn64K, conns := 29405.0, 159697.0, 100000.0
	fmt.Printf("连接内存：10 万连接 × 4KB = %.2f GiB；× 64KB = %.2f GiB（%.1f 倍）\n",
		perConn4K*conns/float64(1<<30), perConn64K*conns/float64(1<<30), perConn64K/perConn4K)

	// 68：风控要在 100 ms 内给出放行、拒绝或复核。
	noSeg := 7.0 + 3.1 + 1.4 + 4.2 + 85.0
	seg := 7.0 + 3.1 + 1.4 + 4.2 + 60.0 + 3.0
	fmt.Printf("风控时延：无分段 %.1f ms（> 100 ms）；分段 %.1f ms（模型 60.0 + 兜底 3.0）；六段静态 P99 合计 47 ms\n", noSeg, seg)

	// 70：审核人力与位图：先算量再谈人数与数据结构。
	daily := 1_000_000.0 * 0.10
	perPerson := 8 * 3600 / 30.0 * (1 - 0.17)
	people := daily / 800
	month := people * 8000
	perItem := month / (daily * 22)
	arrival := daily / 24
	capacity := people * 800 / 24
	bufferedPeople := math.Ceil(people / 0.8)
	fmt.Printf("审核容量：100 万 × 10%% = %.0f 条/天；人均 %.1f 按 800 → %.0f 人、%.0f 万元/月、单条 %.2f 元；到达 %.0f 条/小时 = 满载 %.0f；留 20%% 余量 → %.0f 人、%.0f 万元/月\n",
		daily, perPerson, people, month/10000, perItem, arrival, capacity, bufferedPeople, bufferedPeople*8000/10000)
	bitmapBytes, setBytes, bitmapMem := 125000.0, 32277585.0, 131106.0
	fmt.Printf("计数位图：100 万用户 1 赞位图 %.3f B/用户（%.0f B）对集合 %.2f B/用户（%.0f B）= %.1f×（按 MEMORY USAGE %.0f B 算）\n",
		bitmapBytes/1e6, bitmapBytes, setBytes/1e6, setBytes, setBytes/bitmapMem, bitmapMem)

	// 71：空间索引的格子数与候选放大率。
	cMin, r := 611.0, 1000.0
	k := math.Ceil(r / cMin)
	cells := (2*k + 1) * (2*k + 1)
	fmt.Printf("空间索引：r=%.0f m、p=6 短边 %.0f m → k=ceil(%.3f)=%.0f → %.0f 格；9 格召回 92.65%% → 25 格 100%%，候选放大 1.61 → 3.75（%.2f×）\n",
		r, cMin, r/cMin, k, cells, 3.75/1.61)

	// 69：海量设备把连接变成存量、把消息变成流量。
	devices, interval := 1_000_000.0, 30.0
	rate := devices / interval
	fmt.Printf("海量设备：100 万台 / 30 s = %.0f 条/s → %.1f 亿点/天；全量群控 1 条命令 → 100 万条投递\n",
		rate, rate*86400/1e8)
	fmt.Printf("断网续传：5,000 台 / 10 s = %.0f 条/s × 319 B/条 × 3 天（259200 s）= %.1f GB\n",
		5000.0/10.0, 500.0*319.0*259200.0/1e9)

	// 72：跨区时延的物理下限，以及用户真正看到的可见窗口。
	fmt.Printf("跨区时延：3806 km 光纤 RTT 下限 %.2f ms、5300 km %.2f ms；86 ms 链路单程 43.0 ms、可见窗口 p50 42.5 ms\n",
		3806.0/100, 5300.0/100)

	// 73：首屏预算；SSR 只买到内容早到，买不到交互可用；微前端买的是组织解耦。
	contentCSR, contentSSR := 1291.0, 250.0
	ttiCSR, ttiSSR := 1294.0, 1199.0
	fmt.Printf("前端首屏：SSR 内容就绪 %.0f → %.0f ms（%.1f 倍），可交互 %.0f → %.0f ms（%.0f%%，只省 %.0f ms）；微前端公共库 154974 B 重复占首屏 JS 49.8%%，4G 多等 715 ms\n",
		contentCSR, contentSSR, contentCSR/contentSSR, ttiCSR, ttiSSR, (ttiCSR-ttiSSR)/ttiCSR*100, ttiCSR-ttiSSR)
}

// 对账账：同一件事来两次、晚到、离线、跨区之后，还对不对得上、退不退得回。
func reconcile() {
	// 67：入口幂等键 + 状态机条件更新 + 出口唯一约束。
	seen := map[string]bool{}
	state, charged := "PAYING", 0
	for _, key := range []string{"PAY:order-1001", "PAY:order-1001", "PAY:order-1001-retry", "PAY:order-1001"} {
		if seen[key] || state != "PAYING" {
			continue
		}
		seen[key] = true
		charged++
		state = "PAID"
	}
	fmt.Printf("支付幂等：order-1001 4 次请求 → 扣款 %d 次、状态 %s；同键 2 次返回首次、换键被状态机拒 1 次\n", charged, state)

	// 67：对账不是比总额，是按比对键逐笔分类；复式记账看借贷是否相等。
	type txn struct {
		key                  string
		pStatus, cStatus     string
		pAmt, cAmt           int
		presentP, presentC   bool
		cTimeNearDayBoundary bool
	}
	txns := []txn{
		{"T1", "SUCCESS", "SUCCESS", 1000, 1000, true, true, false},
		{"T2", "SUCCESS", "SUCCESS", 2000, 1800, true, true, false},
		{"T3", "REFUNDED", "SUCCESS", 1000, 1000, true, true, false},
		{"T4", "SUCCESS", "", 1000, 0, true, false, false},
		{"T5", "", "SUCCESS", 0, 1000, false, true, false},
		{"T6", "", "SUCCESS", 0, 1000, false, true, true},
	}
	counts := map[string]int{}
	for _, x := range txns {
		switch {
		case x.cTimeNearDayBoundary:
			counts["时间差"]++
		case x.presentP && !x.presentC:
			counts["短款"]++
		case !x.presentP && x.presentC:
			counts["长款"]++
		case x.pStatus != x.cStatus:
			counts["状态不一致"]++
		case x.pAmt != x.cAmt:
			counts["金额不一致"]++
		default:
			counts["平"]++
		}
	}
	debit, credit := 0, 0
	for _, v := range []int{100000, 98000, 20000, 20000, 2000} {
		debit += v
		credit += v
	}
	fmt.Printf("对账分类：4 笔平台 vs 5 笔渠道 → 平=%d、金额不一致=%d、状态不一致=%d、短款=%d、长款=%d、时间差=%d；复式 5 张凭证 10 条分录 借=贷=%d 分（相等=%v）\n",
		counts["平"], counts["金额不一致"], counts["状态不一致"], counts["短款"], counts["长款"], counts["时间差"], debit, debit == credit)

	// 66：ACK 策略与连续前缀游标、增量分界。
	dup1, dup2, dup3 := 521.0/10000*100, 1218.0/10000*100, 5161.0/10000*100
	cursor := 0
	trace := ""
	pending := map[int]bool{}
	for _, seq := range []int{2, 1, 3} {
		pending[seq] = true
		for pending[cursor+1] {
			delete(pending, cursor+1)
			cursor++
		}
		if trace != "" {
			trace += "→"
		}
		trace += fmt.Sprint(cursor)
	}
	full, oneHour, seventyTwo := 14979131.0, 424866.0, 30904066.0
	fmt.Printf("消息投递：10000 条、丢包 20%% → 逐条 ACK 帧 10521/重复 %.2f%%、批量帧 562/%.2f%%、窗口帧 127/%.2f%%；到达 2,1,3 → 游标 %s\n",
		dup1, dup2, dup3, trace)
	fmt.Printf("增量分界：全量 %.0f B，1 h 增量 %.0f B（%.1f×）；72 h 增量 %.0f B = %.2f%% 全量 → 改走快照\n",
		full, oneHour, full/oneHour, seventyTwo, seventyTwo/full*100)

	// 69：设备影子用版本号做 CAS；delta 只下发还没对齐的项。
	version, delta := 0, 0
	version, delta = 1, 2 // 写 desired(power=true, target_temp=26)
	delta = 1             // 设备上报 power=true 后只剩 target_temp
	current := 2          // 另一个 App 改过一次，版本已到 2
	fmt.Printf("影子版本：写 desired → v%d、delta %d 项；上报 power=true → delta %d 项；拿旧 v1 再写 → 冲突（期望 1，实际 %d）=%v\n",
		version, 2, delta, current, 1 != current)

	// 70：Feed 分页的漂移：offset 在头插 8 条/页时重复 65.6%；双游标 0 重复。
	fmt.Printf("分页漂移：500 条、页 20、每页头插 8 → offset 43 页/828 槽/唯一 500/重复 328（%.1f%%）；双游标 26 页/500 槽/重复 0\n",
		328.0/500*100)

	// 65：封账后迟到只能补记；配额要先原子预扣或 CAS。
	fmt.Printf("计费配额：9 条事件 → t-001 300、t-002 170、迟到补记 50；幂等键漏租户 t-002=70（少 100、%.1f%%）；迟到并进已发账单 350（差 %.1f%%）；1000 并发抢 100 名额：先查再扣放行 1000（超卖 900）、CAS 放行 100（超卖 0）\n",
		100.0/170*100, 50.0/300*100)

	// 72：金额舍入与跨区读：监控的往返口径不等于用户看到的单程窗口。
	var price float64 = 1.005
	amount := price * 100
	fmt.Printf("账目跨区：1.005×100=%.17f → 按分 %.2f 元；两处舍入 73.00 对 72.99 差 0.01 元；replay_lag 80.50 ms = %.2f× 可见窗口 42.5 ms\n",
		amount, math.Floor(amount+0.5)/100, 80.5/42.5)
}
