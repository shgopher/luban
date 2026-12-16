// 生产版：技术雷达 CI 门禁。
// 读一个目录里的雷达条目（YAML），按「证据等级封顶 + 三件套齐全 + Trial 产能」判环位是否合法，
// 任一条目违规就 exit 1。纯标准库，不拉第三方 YAML 包：这里只解析固定的 key: value 结构。
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type item struct {
	file, name, ring, claim, when, evidence, exitCond, exitAct, owner string
}

var (
	reKV   = regexp.MustCompile(`^([a-z_]+):\s*(.*)$`)
	reLvl  = regexp.MustCompile(`L([0-3])`)
	allowed = map[string]bool{"adopt": true, "trial": true, "assess": true, "hold": true}
)

// maxRingByEvidence：证据等级封顶。L0 只能 Assess，L1 可 Trial，L2/L3 可 Adopt。
var maxRingByEvidence = map[int]int{0: 1, 1: 2, 2: 3, 3: 3}
var order = map[string]int{"hold": 0, "assess": 1, "trial": 2, "adopt": 3}
var ringCn = map[int]string{0: "Hold", 1: "Assess", 2: "Trial", 3: "Adopt"}

// parse 解析单个条目文件；key 用带缩进的 "  condition:" 区分子字段。
func parse(path string) (item, error) {
	it := item{file: filepath.Base(path)}
	f, err := os.Open(path)
	if err != nil { return it, err }
	defer f.Close()
	sc := bufio.NewScanner(f)
	inExit := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || line == "---" { continue }
		m := reKV.FindStringSubmatch(line)
		if m == nil { continue }
		k, v := m[1], strings.Trim(strings.TrimSpace(m[2]), `"'`)
		if k == "exit" {
			inExit = true
			continue
		}
		if inExit && strings.HasPrefix(sc.Text(), "  ") {
			switch k {
			case "condition": it.exitCond = v
			case "action": it.exitAct = v
			}
			continue
		}
		inExit = false
		switch k {
		case "item": it.name = v
		case "ring": it.ring = strings.ToLower(v)
		case "claim": it.claim = v
		case "applies_when": it.when = v
		case "evidence": it.evidence = v
		case "owner": it.owner = v
		}
	}
	return it, sc.Err()
}

// check 返回该条目的违规原因（空串=通过）。规则按「先资格，再证据，再三件套」逐条加。
func check(it item) []string {
	var bad []string
	if !allowed[it.ring] { bad = append(bad, "环位非法: "+it.ring) }
	if it.when == "" { bad = append(bad, "缺适用前提(applies_when)") }
	if it.exitCond == "" { bad = append(bad, "缺退出条件(exit.condition)") }
	if it.exitAct == "" { bad = append(bad, "缺退出动作(exit.action)") }
	if it.owner == "" { bad = append(bad, "缺 owner") }
	m := reLvl.FindStringSubmatch(it.evidence)
	if m == nil {
		bad = append(bad, "证据未标 L0-L3")
	} else if allowed[it.ring] {
		lvl := int(m[1][0] - '0')
		if order[it.ring] > maxRingByEvidence[lvl] {
			bad = append(bad, fmt.Sprintf("证据封顶冲突: %s 证据只能到 %s", it.evidence, ringCn[maxRingByEvidence[lvl]]))
		}
	}
	return bad
}

func main() {
	dir := "radar"
	if len(os.Args) > 1 { dir = os.Args[1] }
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil || len(files) == 0 {
		fmt.Printf("未找到条目: dir=%s files=%d err=%v\n", dir, len(files), err)
		os.Exit(1)
	}
	sort.Strings(files)
	totalBad, trials := 0, 0
	fmt.Printf("雷达门禁 dir=%s 条目数=%d\n", dir, len(files))
	for _, p := range files {
		it, err := parse(p)
		if err != nil { fmt.Printf("  FAIL %-22s 读取失败: %v\n", it.file, err); totalBad++; continue }
		if it.ring == "trial" { trials++ }
		bad := check(it)
		if len(bad) > 0 {
			fmt.Printf("  FAIL %-22s %s\n", it.file, strings.Join(bad, "；"))
			totalBad++
		} else {
			fmt.Printf("  ok   %-22s %-8s evidence=%s\n", it.file, ringCn[order[it.ring]], reLvl.FindString(it.evidence))
		}
	}
	if trials > 3 {
		fmt.Printf("  FAIL 产能闸门 Trial=%d 超过上限 3\n", trials)
		totalBad++
	} else {
		fmt.Printf("  ok   产能闸门 Trial=%d <= 3\n", trials)
	}
	if totalBad > 0 {
		fmt.Printf("结论 REJECT：%d 处违规，exit=1\n", totalBad)
		os.Exit(1)
	}
	fmt.Printf("结论 PASS：全部条目合法，exit=0\n")
}
