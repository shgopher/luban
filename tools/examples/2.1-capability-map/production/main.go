// 生产版：CI 里的能力地图门禁。读一份真实 CSV 能力清单，校验三件事：
//   1) 每个能力都有边界与 owner（未映射 → exit 2）
//   2) 单边界承载不超过上限（默认 40% → exit 3）
//   3) 空转边界只提醒，不卡口
// -dry-run 把卡口降级为告警（可退：先观察再收紧）。
package main

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

type capability struct{ name, boundary, owner string }

const loadLimitPct = 40

func readCSV(path string) ([]capability, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	var out []capability
	for i, row := range rows {
		if i == 0 && strings.TrimSpace(row[0]) == "name" {
			continue // 跳过表头
		}
		if len(row) < 3 {
			return nil, fmt.Errorf("第 %d 行不足 3 列", i+1)
		}
		out = append(out, capability{strings.TrimSpace(row[0]), strings.TrimSpace(row[1]), strings.TrimSpace(row[2])})
	}
	return out, nil
}

func fileSHA(path string) string {
	b, _ := os.ReadFile(path)
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:12])
}

func main() {
	file := flag.String("file", "capabilities.csv", "能力清单 CSV 路径")
	dry := flag.Bool("dry-run", false, "降级为告警：不返回失败码（可退）")
	flag.Parse()

	caps, err := readCSV(*file)
	if err != nil {
		fmt.Printf("READ_ERROR=1 path=%s err=%v\n", *file, err)
		os.Exit(4)
	}

	load := map[string]int{}
	declared := []string{"订单中心", "库存中心", "风控中心", "履约中心", "财务中心", "营销中心"}
	seen := map[string]bool{}
	unmapped := []string{}
	mapped := 0
	for _, c := range caps {
		if c.boundary == "" || c.owner == "" {
			unmapped = append(unmapped, c.name)
			continue
		}
		mapped++
		load[c.boundary]++
		if !seen[c.boundary] {
			seen[c.boundary] = true
		}
	}

	fmt.Printf("FILE=%s SHA256_12=%s CAPS=%d MAPPED=%d UNMAPPED=%d\n", *file, fileSHA(*file), len(caps), mapped, len(unmapped))
	fmt.Printf("UNMAPPED_LIST=%v\n", unmapped)
	over := []string{}
	for _, b := range declared {
		n := load[b]
		fmt.Printf("  %s=%d\n", b, n)
		if mapped > 0 && n*100/mapped > loadLimitPct {
			over = append(over, b)
		}
	}
	sort.Strings(over)
	fmt.Printf("OVERLOAD_LIST=%v LIMIT=%d%%\n", over, loadLimitPct)

	exit := 0
	reason := "PASS"
	if len(unmapped) > 0 {
		exit, reason = 2, "HAS_UNMAPPED"
	} else if len(over) > 0 {
		exit, reason = 3, "HAS_OVERLOAD"
	}
	if *dry && exit != 0 {
		fmt.Printf("DRY_RUN=1 WOULD_EXIT=%d REASON=%s ACTUAL_EXIT=0\n", exit, reason)
		exit = 0
	} else {
		fmt.Printf("REASON=%s\n", reason)
	}
	fmt.Printf("GATE_EXIT=%d\n", exit)
	os.Exit(exit)
}
