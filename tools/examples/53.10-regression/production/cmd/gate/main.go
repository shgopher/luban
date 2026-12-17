// gate 是生产版回归门禁：读 JUnit XML 的 baseline 与 current，
// 只对「新增失败」返回 1；同时检查 defects.json 里标 Fixed 的缺陷
// 是否有一条回归用例守住（用例名出现在 current 且通过）。
package main

import (
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

type junitSuites struct {
	Suites []junitSuite `xml:"testsuite"`
}
type junitSuite struct {
	Cases []junitCase `xml:"testcase"`
}
type junitCase struct {
	Name    string `xml:"name,attr"`
	Failure []struct {
		Message string `xml:"message,attr"`
	} `xml:"failure"`
	Skipped []struct{} `xml:"skipped"`
}

type defect struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	Regression string `json:"regression_test"`
}

func loadJUnit(path string) (map[string]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var js junitSuites
	if err := xml.Unmarshal(b, &js); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, s := range js.Suites {
		for _, c := range s.Cases {
			st := "passed"
			if len(c.Failure) > 0 {
				st = "failed"
			} else if len(c.Skipped) > 0 {
				st = "skipped"
			}
			out[c.Name] = st
		}
	}
	return out, nil
}

func main() {
	basePath := flag.String("baseline", "baseline.xml", "last green 的 JUnit XML")
	curPath := flag.String("current", "current.xml", "本次的 JUnit XML")
	defPath := flag.String("defects", "defects.json", "缺陷库快照")
	reportOnly := flag.Bool("report-only", false, "只报告不阻断")
	flag.Parse()

	base, err := loadJUnit(*basePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取基线失败:", err)
		os.Exit(2)
	}
	cur, err := loadJUnit(*curPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取本次结果失败:", err)
		os.Exit(2)
	}

	var newFail, still, fixed, skipped []string
	for n, st := range cur {
		switch {
		case st == "failed" && base[n] != "failed":
			newFail = append(newFail, n)
		case st == "failed":
			still = append(still, n)
		case base[n] == "failed" && st == "passed":
			fixed = append(fixed, n)
		case st == "skipped":
			skipped = append(skipped, n)
		}
	}
	sort.Strings(newFail)
	sort.Strings(still)
	sort.Strings(fixed)
	fmt.Printf("新增失败 %d %v / 仍失败 %d %v / 已修复 %d %v / 跳过 %d %v\n",
		len(newFail), newFail, len(still), still, len(fixed), fixed, len(skipped), skipped)

	b, err := os.ReadFile(*defPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取缺陷库失败:", err)
		os.Exit(2)
	}
	var wrap struct {
		Defects []defect `json:"defects"`
	}
	if err := json.Unmarshal(b, &wrap); err != nil {
		fmt.Fprintln(os.Stderr, "解析缺陷库失败:", err)
		os.Exit(2)
	}
	var unguarded []string
	for _, d := range wrap.Defects {
		if d.Status != "Fixed" {
			continue
		}
		st, ok := cur[d.Regression]
		if !ok || st != "passed" {
			unguarded = append(unguarded, fmt.Sprintf("%s(%s)", d.ID, strings.TrimSpace(d.Regression)))
		}
	}
	sort.Strings(unguarded)
	fmt.Printf("标 Fixed 却无回归用例守住: %d %v\n", len(unguarded), unguarded)

	block := len(newFail) > 0 || len(unguarded) > 0
	if block && !*reportOnly {
		fmt.Println("门禁: BLOCK exit 1")
		os.Exit(1)
	}
	if block && *reportOnly {
		fmt.Println("门禁: REPORT-ONLY exit 0 (仅告警，不阻断)")
		return
	}
	fmt.Println("门禁: PASS exit 0")
}
