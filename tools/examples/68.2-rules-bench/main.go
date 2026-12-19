// 10 条风控规则：决策表（规则是数据 + 通用解释器）vs 硬编码 if/else，同一请求池每条跑 500 万次 × 5 轮取中位。
package main

import (
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strings"
	"time"
)

// >>> RULES
// 规则是数据：字段名、比较符、阈值、动作；出现顺序即优先级。
var rules = []ruleDef{
	{"R1", []cond{{"is_black", "==", 1}}, "reject"},
	{"R2", []cond{{"is_white", "==", 1}}, "pass"},
	{"R3", []cond{{"amount", ">", 50000}}, "reject"},
	{"R4", []cond{{"new_device", "==", 1}, {"amount", ">", 10000}}, "verify"},
	{"R5", []cond{{"cnt_1h", ">", 20}}, "reject"},
	{"R6", []cond{{"amt_1h", ">", 100000}}, "verify"},
	{"R7", []cond{{"foreign_ip", "==", 1}}, "verify"},
	{"R8", []cond{{"night", "==", 1}, {"amount", ">", 5000}}, "verify"},
	{"R9", []cond{{"age_days", "<", 1}, {"amount", ">", 500}}, "verify"},
	{"R10", []cond{{"score", ">", 0.8}}, "verify"},
}

// <<< RULES_END

// >>> TABLE_IMPL
type cond struct {
	field, op string
	val       float64
}

type ruleDef struct {
	id     string
	conds  []cond
	action string
}

// value 是通用解释器的字段取值：按字段名在请求里取值，新增字段只改这里。
func value(r req, field string) float64 {
	switch field {
	case "is_black":
		return float64(r.isBlack)
	case "is_white":
		return float64(r.isWhite)
	case "amount":
		return float64(r.amount)
	case "new_device":
		return float64(r.newDevice)
	case "cnt_1h":
		return float64(r.cnt1h)
	case "amt_1h":
		return float64(r.amt1h)
	case "foreign_ip":
		return float64(r.foreignIP)
	case "night":
		return float64(r.night)
	case "age_days":
		return float64(r.ageDays)
	case "score":
		return r.score
	}
	return 0
}

func decideTable(r req) string {
	for _, ru := range rules {
		hit := true
		for _, c := range ru.conds {
			x := value(r, c.field)
			switch c.op {
			case ">":
				hit = x > c.val
			case "<":
				hit = x < c.val
			default:
				hit = x == c.val
			}
			if !hit {
				break
			}
		}
		if hit {
			return ru.action
		}
	}
	return "pass"
}

// <<< TABLE_IMPL_END

// >>> CODE_IMPL
func decideCode(r req) string {
	if r.isBlack == 1 {
		return "reject"
	}
	if r.isWhite == 1 {
		return "pass"
	}
	if r.amount > 50000 {
		return "reject"
	}
	if r.newDevice == 1 && r.amount > 10000 {
		return "verify"
	}
	if r.cnt1h > 20 {
		return "reject"
	}
	if r.amt1h > 100000 {
		return "verify"
	}
	if r.foreignIP == 1 {
		return "verify"
	}
	if r.night == 1 && r.amount > 5000 {
		return "verify"
	}
	if r.ageDays < 1 && r.amount > 500 {
		return "verify"
	}
	if r.score > 0.8 {
		return "verify"
	}
	return "pass"
}

// <<< CODE_IMPL_END

type req struct {
	isBlack, isWhite, newDevice, foreignIP, night int
	amount, cnt1h, amt1h, ageDays                 int
	score                                         float64
}

const (
	poolN  = 1000
	iter   = 5_000_000
	rounds = 5
	qps    = 20_000
)

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func makePool(n int) []req { // 合成请求：让 10 条规则都有命中
	rnd := rand.New(rand.NewSource(42))
	amounts := []int{50, 300, 800, 3000, 9000, 30000, 80000}
	cnts := []int{0, 3, 8, 15, 25, 40}
	amts := []int{0, 5000, 60000, 150000}
	ages := []int{0, 1, 30, 365}
	scores := []float64{0.1, 0.4, 0.7, 0.85, 0.95}
	pool := make([]req, 0, n)
	for i := 0; i < n; i++ {
		pool = append(pool, req{
			isBlack:   b2i(rnd.Float64() < 0.01),
			isWhite:   b2i(rnd.Float64() < 0.02),
			amount:    amounts[rnd.Intn(len(amounts))],
			newDevice: b2i(rnd.Float64() < 0.15),
			cnt1h:     cnts[rnd.Intn(len(cnts))],
			amt1h:     amts[rnd.Intn(len(amts))],
			foreignIP: b2i(rnd.Float64() < 0.05),
			night:     b2i(rnd.Float64() < 0.30),
			ageDays:   ages[rnd.Intn(len(ages))],
			score:     scores[rnd.Intn(len(scores))],
		})
	}
	return pool
}

func bench(fn func(req) string, pool []req) time.Duration {
	sink := 0
	for i := 0; i < 20_000; i++ {
		sink += len(fn(pool[i%poolN])) // 预热，避免首轮编译/缓存影响
	}
	ts := make([]time.Duration, rounds)
	for k := 0; k < rounds; k++ {
		t0 := time.Now()
		for i := 0; i < iter; i++ {
			sink += len(fn(pool[i%poolN]))
		}
		ts[k] = time.Since(t0)
	}
	if sink == -1 {
		fmt.Println("impossible")
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i] < ts[j] })
	return ts[rounds/2]
}

func loc(begin, end string) int { // 数标记区间的有效行（非空非注释）
	data, err := os.ReadFile("main.go")
	if err != nil {
		return 0
	}
	inside, n := false, 0
	for _, ln := range strings.Split(string(data), "\n") {
		if strings.Contains(ln, begin) {
			inside = true
			continue
		}
		if strings.Contains(ln, end) {
			break
		}
		s := strings.TrimSpace(ln)
		if inside && s != "" && !strings.HasPrefix(s, "//") {
			n++
		}
	}
	return n
}

func main() {
	pool := makePool(poolN)
	tCode, tTable := bench(decideCode, pool), bench(decideTable, pool)
	diff := 0
	dist := map[string]int{}
	for _, r := range pool {
		a, b := decideCode(r), decideTable(r)
		if a != b {
			diff++
		}
		dist[a]++
	}
	nsCode := float64(tCode.Nanoseconds()) / iter
	nsTable := float64(tTable.Nanoseconds()) / iter
	extra := nsTable - nsCode
	fixedDays, saveDays := 10.0, 0.75-0.15

	fmt.Printf("请求池 %d 条 × %d 次 × %d 轮取中位（纯内存解释执行、无网络/DB）\n", poolN, iter, rounds)
	fmt.Printf("硬编码 %v  %.1f ns/次\n", tCode, nsCode)
	fmt.Printf("决策表 %v  %.1f ns/次  = %.2f×（每次多 %.1f ns）\n", tTable, nsTable, nsTable/nsCode, extra)
	fmt.Printf("决策一致性：%d/%d 相同，差异 %d 条；分布 ", poolN-diff, poolN, diff)
	keys := []string{"pass", "reject", "verify"}
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, dist[k]))
	}
	fmt.Println(strings.Join(parts, "，"))
	fmt.Printf("QPS=%d 时额外 CPU ≈ %.4f 核\n", qps, extra*1e-9*qps)
	nRules := loc(">>> RULES", "<<< RULES_END")
	nTable := loc(">>> TABLE_IMPL", "<<< TABLE_IMPL_END")
	nCode := loc(">>> CODE_IMPL", "<<< CODE_IMPL_END")
	fmt.Printf("有效代码行：硬编码 %d 行；决策表 = 规则数据 %d 行 + 解释器 %d 行 = %d 行（%.2f×）\n",
		nCode, nRules, nTable, nRules+nTable, float64(nRules+nTable)/float64(nCode))
	fmt.Printf("回本变更次数 = 引擎固定 %.0f 人日 ÷ 每次省 %.2f 人日 = %.1f 次\n", fixedDays, saveDays, fixedDays/saveDays)
	for _, pm := range []float64{0.5, 1, 2, 4, 12} {
		fmt.Printf("  月变更 %4.1f 次 → 年 %3.0f 次 → 回本 %5.1f 个月\n", pm, pm*12, fixedDays/saveDays/pm)
	}
}
