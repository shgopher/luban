package main

// 原理版：把「还说不请」的需求挡在评审前。
// 只看三件事：模糊词有没有数字兜底；分位有没有负载前提；两种口径能不能对齐。
import (
	"fmt"
	"regexp"
	"strings"
)

var (
	fuzzyWords = []string{"快", "稳", "高并发", "实时", "海量", "安全"}
	hasNum     = regexp.MustCompile(`[0-9]`)
	hasPct     = regexp.MustCompile(`P[0-9]{2}|分位|平均`)
	hasLoad    = regexp.MustCompile(`@|QPS|TPS|并发|峰值`)
)

var before = []string{
	"下单接口要快，P99 <= 300ms @ 8000 QPS，持续 30 分钟",
	"系统在大促期间要稳定，不能崩",
	"峰值 8000 QPS 下，订单服务可用性 99.95%，年停机 <= 4.38 小时",
	"订单查询 P99 <= 200ms",
}

var after = []string{
	"下单接口 P99 <= 300ms @ 8000 QPS，持续 30 分钟",
	"大促峰值 8000 QPS 持续 30 分钟，订单服务可用性 99.95%",
	"峰值 8000 QPS 下，订单服务可用性 99.95%，年停机 <= 4.38 小时",
	"订单查询 P99 <= 200ms @ 3000 QPS",
}

func check(label string, lines []string) int {
	bad, warn := 0, 0
	fmt.Printf("%s：检查 %d 条\n", label, len(lines))
	for i, s := range lines {
		hit := []string{}
		for _, w := range fuzzyWords {
			if strings.Contains(s, w) {
				hit = append(hit, w)
			}
		}
		switch {
		case len(hit) > 0 && !hasNum.MatchString(s):
			fmt.Printf("  ✗ L%d 模糊词「%s」无数字：%s\n", i+1, strings.Join(hit, "/"), s)
			bad++
		case hasPct.MatchString(s) && !hasLoad.MatchString(s):
			fmt.Printf("  ⚠ L%d 有分位却没负载：%s\n", i+1, s)
			warn++
		}
	}
	code := 0
	if bad > 0 {
		code = 1
	}
	fmt.Printf("结论：不可判定 %d 条，缺负载 %d 条，退出码=%d\n", bad, warn, code)
	return code
}

func main() {
	check("翻译前", before)
	check("翻译后", after)
}
