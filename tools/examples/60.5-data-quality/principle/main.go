package main

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

type day struct {
	i, rows, fresh         int
	nullRate, dupRate, gmv float64
}

func median(xs []float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// zRule 朴素 3σ：把当前值也算进均值和标准差，异常越大，方差被撑得越大。
func zRule(win []float64, x, k float64) bool {
	all := append(append([]float64(nil), win...), x)
	var sum, sq float64
	for _, v := range all {
		sum += v
		sq += v * v
	}
	mu := sum / float64(len(all))
	sd := math.Sqrt(sq/float64(len(all)) - mu*mu)
	return sd > 0 && math.Abs(x-mu)/sd > k
}

// madRule 中位数 + MAD（绝对中位差）：50% 崩溃点，少量异常拉不偏基线。
func madRule(win []float64, x, k float64) bool {
	all := append(append([]float64(nil), win...), x)
	med := median(all)
	dev := make([]float64, len(all))
	for i, v := range all {
		dev[i] = math.Abs(v - med)
	}
	sigma := 1.4826 * median(dev)
	if sigma == 0 {
		return x != med
	}
	return math.Abs(x-med)/sigma > k
}

// robust 是五条规则：行数/金额走 MAD，空值率/重复率走固定下限，新鲜度走阈值。
func robust(d day, win []day) []string {
	var r, n, u, g []float64
	for _, x := range win {
		r, n, u, g = append(r, float64(x.rows)), append(n, x.nullRate), append(u, x.dupRate), append(g, x.gmv)
	}
	var fs []string
	if madRule(r, float64(d.rows), 4) {
		fs = append(fs, fmt.Sprintf("行数 %d（基线中位 %.0f）", d.rows, median(append(r, float64(d.rows)))))
	}
	if d.nullRate > math.Max(0.02, 3*median(n)) {
		fs = append(fs, fmt.Sprintf("空值率 %.2f%%", d.nullRate*100))
	}
	if d.dupRate > math.Max(0.01, 3*median(u)) {
		fs = append(fs, fmt.Sprintf("重复率 %.2f%%", d.dupRate*100))
	}
	if madRule(g, d.gmv, 4) {
		fs = append(fs, fmt.Sprintf("GMV %.0f（基线中位 %.0f）", d.gmv, median(append(g, d.gmv))))
	}
	if d.fresh > 60 {
		fs = append(fs, fmt.Sprintf("新鲜度 %d 分钟", d.fresh))
	}
	return fs
}

func main() {
	f, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer f.Close()
	rows, _ := csv.NewReader(f).ReadAll()
	atoi := func(s string) int { v, _ := strconv.Atoi(s); return v }
	atof := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
	days := make([]day, 0, len(rows)-1)
	for _, r := range rows[1:] {
		days = append(days, day{atoi(r[0]), atoi(r[1]), atoi(r[4]), atof(r[2]), atof(r[3]), atof(r[5])})
	}

	fmt.Printf("%3s %6s %7s %7s %8s %5s %-3s %s\n", "日", "行数", "空值率", "重复率", "GMV", "延迟", "3σ", "鲁棒检测")
	zIn, rIn, zFP, rFP := 0, 0, 0, 0
	var gate []string
	for i := 7; i < len(days); i++ {
		d, win := days[i], days[i-7:i]
		var rWin []float64
		for _, x := range win {
			rWin = append(rWin, float64(x.rows))
		}
		z := zRule(rWin, float64(d.rows), 3)
		fs := robust(d, win)
		text := strings.Join(fs, "；")
		if i >= 19 {
			mark, out := "·", text
			if z {
				mark = "⚠"
			}
			if out == "" {
				out = "·"
			}
			fmt.Printf("%3d %6d %6.2f%% %6.2f%% %8.0f %4dm %-3s %s\n", d.i, d.rows, d.nullRate*100, d.dupRate*100, d.gmv, d.fresh, mark, out)
		}
		if i >= 24 && i <= 28 { // 注入异常 D25–D29
			if z {
				zIn++
			}
			if len(fs) > 0 {
				rIn++
			}
		} else if i == 19 || i >= 20 && i <= 23 || i == 29 { // 合法尖峰 D20 + 平静日 D21–D24、D30
			if i != 19 && z {
				zFP++
			}
			if i != 19 && len(fs) > 0 {
				rFP++
			}
		}
		if i >= 24 && i <= 28 { // D25–D29 的阻断级别
			level := "P1 告警"
			for _, s := range fs {
				if strings.HasPrefix(s, "行数") || strings.HasPrefix(s, "空值率") || strings.HasPrefix(s, "重复率") {
					level = "P0 阻断"
				}
			}
			gate = append(gate, fmt.Sprintf("  D%d: %s -> %s", d.i, level, text))
		}
	}
	fmt.Printf("\n注入异常 5 个；3σ 命中 %d/5，误报 %d\n", zIn, zFP)
	fmt.Printf("              鲁棒命中 %d/5，误报 %d\n", rIn, rFP)
	fmt.Println("\n门禁判定：")
	for _, g := range gate {
		fmt.Println(g)
	}
}
