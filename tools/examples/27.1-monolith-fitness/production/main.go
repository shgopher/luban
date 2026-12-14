package main

// 生产版：发布通道体检工具 release-gate。
// 从团队发布统计（TSV：团队 / 每天发布次数 / 单次窗口分钟）算出共享发布通道的利用率 ρ，
// 给出「继续单体 / 优化窗口 / 准备拆分 / 必须拆分」的分级建议，并作为 CI 门禁返回退出码。
// 真实产品接入：把 TSV 换成 CI 系统导出的发布统计即可；这里用夹具演示同一套计算。

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const dayMin = 1440.0

type stat struct {
	team    string
	perDay  float64
	window  float64
}

func load(path string) ([]stat, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开数据文件失败: %w", err)
	}
	defer f.Close()
	var out []stat
	sc := bufio.NewScanner(f)
	line := 0
	for sc.Scan() {
		line++
		row := strings.Split(sc.Text(), "\t")
		if line == 1 && row[0] == "team" {
			continue // 表头
		}
		if len(row) != 3 {
			return nil, fmt.Errorf("第 %d 行列数错误: 要 3 列得到 %d 列", line, len(row))
		}
		perDay, e1 := strconv.ParseFloat(row[1], 64)
		window, e2 := strconv.ParseFloat(row[2], 64)
		if e1 != nil || e2 != nil {
			return nil, fmt.Errorf("第 %d 行数字解析失败: perDay=%q window=%q", line, row[1], row[2])
		}
		if window <= 0 {
			return nil, fmt.Errorf("第 %d 行窗口分钟必须 > 0，得到 %.0f", line, window)
		}
		out = append(out, stat{row[0], perDay, window})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("数据文件没有有效数据行")
	}
	return out, nil
}

func main() {
	if len(os.Args) != 3 {
		fmt.Println("用法: release-gate <发布统计.tsv> <模式: check|observe>")
		fmt.Println("  check   : ρ≥0.7 退出 1（CI 门禁）")
		fmt.Println("  observe : 只体检不拦截，退出 0（灰度接入）")
		os.Exit(2)
	}
	path, mode := os.Args[1], os.Args[2]
	if mode != "check" && mode != "observe" {
		fmt.Printf("未知模式 %q（只认 check / observe）\n", mode)
		os.Exit(2)
	}
	stats, err := load(path)
	if err != nil {
		fmt.Println("release-gate 体检失败:", err)
		os.Exit(3)
	}
	// λ = 各团队每天发布次数之和 / 1440；μ = 1/平均窗口；ρ = λ/μ
	var perDayTotal, windowSum float64
	for _, s := range stats {
		perDayTotal += s.perDay
		windowSum += s.window
	}
	avgWindow := windowSum / float64(len(stats))
	lambda := perDayTotal / dayMin
	mu := 1 / avgWindow
	rho := lambda / mu

	fmt.Printf("release-gate · %d 个团队 · 模式=%s\n", len(stats), mode)
	fmt.Printf("每天发布=%.0f 次  平均窗口=%.1f 分钟\n", perDayTotal, avgWindow)
	fmt.Printf("到达率 λ=%.5f 次/分  服务率 μ=%.5f 次/分  利用率 ρ=%.2f\n", lambda, mu, rho)

	verdict, hint, code := "", "", 0
	switch {
	case rho >= 1:
		verdict, hint, code = "必须拆分", "队列无界增长：拆发布通道或缩短窗口", 1
	case rho >= 0.7:
		verdict, hint, code = "准备拆分", "接近饱和：先按模块边界拆出独立发布单元", 1
	case rho >= 0.5:
		verdict, hint, code = "优化窗口", "还能扛：优先压缩构建/审批时间", 0
	default:
		verdict, hint, code = "继续单体", "通道富余：无需为想象中的规模拆分", 0
	}
	if mode == "observe" {
		fmt.Printf("判定(observe，仅告警不拦截): %s —— %s\n", verdict, hint)
		fmt.Println("退出码=0（observe 模式永远不拦截，用于灰度接入）")
		os.Exit(0)
	}
	fmt.Printf("判定: %s —— %s\n", verdict, hint)
	fmt.Printf("退出码=%d\n", code)
	os.Exit(code)
}
