// 生产版：读 docker stats 的真实采样 JSONL，算一次可验、可退的 rightsizing 方案。
// 只依赖标准库：GO111MODULE=off go run main.go -stats production/raw/stats3.jsonl
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

type stat struct {
	Name     string `json:"Name"`
	CPUPerc  string `json:"CPUPerc"`
	MemUsage string `json:"MemUsage"`
}

func parseBytes(s string) float64 {
	units := []struct {
		suffix string
		mult   float64
	}{{"GiB", 1 << 30}, {"MiB", 1 << 20}, {"KiB", 1 << 10}, {"GB", 1e9}, {"MB", 1e6}, {"B", 1}}
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			v, err := strconv.ParseFloat(strings.TrimSuffix(s, u.suffix), 64)
			if err == nil {
				return v * u.mult
			}
		}
	}
	return 0
}

func ceilTo(v, step float64) float64 {
	return math.Ceil(v/step) * step
}

func main() {
	statsPath := flag.String("stats", "production/raw/stats3.jsonl", "docker stats --format '{{json .}}' 的输出")
	orders := flag.Float64("orders", 500000, "月订单量")
	priceCPU := flag.Float64("price-cpu", 120, "vCPU 月单价（元，示例价）")
	priceMem := flag.Float64("price-mem", 30, "GiB 内存月单价（元，示例价）")
	headroom := flag.Float64("headroom", 1.5, "推荐规格相对实测峰值的余量")
	minCPU := flag.Float64("min-cpu", 0.5, "CPU 推荐下限（核）")
	maxCut := flag.Float64("max-cut", 60, "单次降配的降幅护栏（%）")
	dryRun := flag.Bool("dry-run", false, "只出方案，不改动容器")
	flag.Parse()

	f, err := os.Open(*statsPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读统计失败：%v\n", err)
		os.Exit(1)
	}
	defer f.Close()

	var stats []stat
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var s stat
		if err := json.Unmarshal(sc.Bytes(), &s); err != nil {
			continue
		}
		stats = append(stats, s)
	}
	if len(stats) == 0 {
		fmt.Fprintf(os.Stderr, "REFUSED: 没有可用样本（0 条）\n")
		os.Exit(1)
	}

	name := stats[len(stats)-1].Name
	peakCPU, peakMem, memLimit := 0.0, 0.0, 0.0
	for _, s := range stats {
		cpu, _ := strconv.ParseFloat(strings.TrimSuffix(s.CPUPerc, "%"), 64)
		parts := strings.Split(s.MemUsage, "/")
		if len(parts) != 2 {
			continue
		}
		mem, lim := parseBytes(strings.TrimSpace(parts[0])), parseBytes(strings.TrimSpace(parts[1]))
		if cpu > peakCPU {
			peakCPU = cpu
		}
		if mem > peakMem {
			peakMem = mem
		}
		memLimit = lim
	}
	if peakMem <= 0 || memLimit <= 0 {
		fmt.Fprintf(os.Stderr, "REFUSED: 内存采样无效（峰值 %.0f B，上限 %.0f B）\n", peakMem, memLimit)
		os.Exit(1)
	}

	// 推荐值：峰值 × 余量，再向上取整；内存按 64MiB 步进，CPU 按 0.1 核步进，且有下限
	recMem := ceilTo(peakMem*(*headroom), 64<<20)
	recCPU := ceilTo(peakCPU/100*(*headroom), 0.1)
	if recCPU < *minCPU {
		recCPU = *minCPU
	}
	curCPU := 1.0 // 本例容器启动时 --cpus=1
	before := curCPU*(*priceCPU) + (memLimit/(1<<30))*(*priceMem)
	after := recCPU*(*priceCPU) + (recMem/(1<<30))*(*priceMem)
	saving := before - after
	cutPct := saving / before * 100

	fmt.Printf("%s：%d 个样本，内存峰值 %.1f MiB / 上限 %.0f MiB，CPU 峰值 %.2f%% / 上限 %.2f 核\n",
		name, len(stats), peakMem/(1<<20), memLimit/(1<<20), peakCPU, curCPU)
	fmt.Printf("推荐规格：内存 %.0f MiB（峰值 ×%.1f 向上取整 64MiB），CPU %.2f 核（下限 %.2f）\n",
		recMem/(1<<20), *headroom, recCPU, *minCPU)
	fmt.Printf("月成本：%.2f 元 → %.2f 元，省 %.2f 元（%.1f%%）\n", before, after, saving, cutPct)
	fmt.Printf("按 %.0f 单摊：每万单 %.2f 元 → %.2f 元\n",
		*orders, before/(*orders)*10000, after/(*orders)*10000)

	if cutPct > *maxCut {
		fmt.Printf("REFUSED: 单次降配 %.1f%% 超过护栏 %.1f%%（-max-cut），需二次评审\n", cutPct, *maxCut)
		os.Exit(1)
	}
	fmt.Printf("护栏：单次降幅 %.1f%% ≤ %.1f%% → PASS\n", cutPct, *maxCut)
	if *dryRun {
		fmt.Println("dry-run：只出方案，未改动任何容器")
		return
	}
	fmt.Printf("执行命令（人工确认后）：\n  docker update --memory=%.0fm --memory-swap=%.0fm --cpus=%.2f %s\n",
		recMem/(1<<20), recMem/(1<<20), recCPU, name)
}