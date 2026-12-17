// 可维护性三个子项的最小模型：可复用（重试函数被两处复用）、技术债（利息/偿还优先级）、可分析（结构化日志）。
// 教学模型；真实 git 历史度量在 ../production。
// 跑法：go run .   需要 Go 1.24+，无第三方依赖。
package main

import (
	"fmt"
	"log/slog"
	"os"
	"sort"
)

// ---- 可复用性：一个带次数上限的通用重试函数，被两个调用方复用 ----
func withRetry(attempts int, fn func() error) (int, error) {
	var err error
	for i := 1; i <= attempts; i++ {
		if err = fn(); err == nil {
			return i, nil
		}
	}
	return attempts, err
}

// ---- 技术债：principal=修复所需本金（人日），rate=年利息比例 ----
type debt struct {
	name      string
	principal float64
	rate      float64
	fixCost   float64 // 一次修掉要花的人日
}

func main() {
	calls := map[string]int{}
	for _, svc := range []string{"order", "payment"} {
		n := 0
		_, _ = withRetry(3, func() error { n++; if n < 2 { return fmt.Errorf("temporary") }; return nil })
		calls[svc] = n
	}
	fmt.Println("① 可复用性：同一个 withRetry 被 order/payment 复用，各自尝试次数如下")
	fmt.Printf("   calls=%v reuse_sites=%d duplicate_retry_impl=0\n", calls, len(calls))

	depts := []debt{
		{"订单服务上帝类", 40, 0.25, 20},
		{"支付模块缺测试", 30, 0.40, 12},
		{"前端重复组件", 15, 0.15, 4},
	}
	fmt.Println("② 技术债账本：年利息 = 本金×年化利率；偿还优先级按 年利息/修复成本 降序")
	sort.Slice(depts, func(i, j int) bool {
		return (depts[i].principal*depts[i].rate)/depts[i].fixCost > (depts[j].principal*depts[j].rate)/depts[j].fixCost
	})
	for i, d := range depts {
		annual := d.principal * d.rate
		ratio := annual / d.fixCost
		fmt.Printf("   #%d %-10s 本金%.0f人日 年利息%.1f人日 修复%.0f人日 利息/成本=%.2f 回本月数=%.1f\n",
			i+1, d.name, d.principal, annual, d.fixCost, ratio, d.fixCost/(annual/12))
	}

	fmt.Println("③ 可分析性：结构化日志带 trace_id / order_id / error_code，排查不用靠猜")
	lg := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(lg)
	lg.Info("order failed", "trace_id", "t-7f3a", "order_id", "A1", "error_code", "E5001", "attempt", 2)
}
