// 生产版证据检查器：读真实目录里的日志文件修改时间与演练记录日期，
// 再按 controls.csv 逐项核对证据文件是否存在。只用标准库。
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	root := flag.String("root", "evidence", "证据根目录")
	today := flag.String("today", "2026-12-16", "检查基准日 YYYY-MM-DD")
	minAudit := flag.Int("min-audit", 180, "日志最少保留天数")
	maxDrill := flag.Int("max-drill", 90, "演练最晚距今天数")
	flag.Parse()

	base, err := time.Parse("2006-01-02", *today)
	if err != nil {
		fmt.Println("ERROR=bad today")
		os.Exit(1)
	}
	if _, err := os.Stat(*root); err != nil {
		fmt.Printf("ERROR=missing evidence root: %s\n", *root)
		os.Exit(2)
	}

	entries, err := os.ReadDir(filepath.Join(*root, "audit"))
	if err != nil || len(entries) == 0 {
		fmt.Println("ERROR=no audit log")
		os.Exit(2)
	}
	// 看最早那份日志：它决定日志覆盖了多长的时间窗口。
	maxDays := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, _ := e.Info()
		days := int(base.Sub(info.ModTime()).Hours() / 24)
		if days > maxDays {
			maxDays = days
		}
	}
	fmt.Printf("AUDIT_DAYS=%d MIN=%d\n", maxDays, *minAudit)
	if maxDays < *minAudit {
		fmt.Printf("ERROR=audit retention %d < %d\n", maxDays, *minAudit)
		os.Exit(3)
	}

	des, _ := os.ReadDir(filepath.Join(*root, "drill"))
	newest := int(^uint(0) >> 1)
	for _, e := range des {
		name := e.Name()
		if !strings.HasPrefix(name, "drill-") {
			continue
		}
		date := strings.TrimSuffix(strings.TrimPrefix(name, "drill-"), ".txt")
		d, err := time.Parse("2006-01-02", date)
		if err != nil {
			continue
		}
		age := int(base.Sub(d).Hours() / 24)
		if age < newest {
			newest = age
		}
	}
	fmt.Printf("DRILL_AGE=%d MAX=%d\n", newest, *maxDrill)
	if newest > *maxDrill {
		fmt.Printf("ERROR=drill too old %d > %d\n", newest, *maxDrill)
		os.Exit(4)
	}

	f, err := os.Open(filepath.Join(*root, "controls.csv"))
	if err != nil {
		fmt.Println("ERROR=no controls.csv")
		os.Exit(2)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	total, ok := 0, 0
	for sc.Scan() {
		parts := strings.Split(sc.Text(), ",")
		if len(parts) != 3 || parts[0] == "id" {
			continue
		}
		total++
		if _, err := os.Stat(filepath.Join(*root, parts[2])); err == nil {
			ok++
		} else {
			fmt.Printf("MISSING=%s %s\n", parts[0], parts[2])
		}
	}
	fmt.Printf("CONTROLS=%d/%d\n", ok, total)
	if total == 0 || ok != total {
		os.Exit(5)
	}
	fmt.Println("VERDICT=PASS")
}
