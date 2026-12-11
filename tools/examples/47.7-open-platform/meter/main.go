package main

// 只干一件事：把网关访问日志读成账单。
// 同一份日志，按三种口径算出来三个不同的数——这正是不写清口径就会吵架的原因。

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// 单价与阶梯：和 principle/bill 完全一致。生产上应该共用一张价目表，改一处就必须改两处。
const (
	freeCalls = 1_000_000
	tier2Cap  = 10_000_000
	tier2Rate = 0.20 / 1000
	tier3Rate = 0.10 / 1000
)

func bill(calls int) float64 {
	if calls <= freeCalls {
		return 0
	}
	if calls <= tier2Cap {
		return float64(calls-freeCalls) * tier2Rate
	}
	return float64(tier2Cap-freeCalls)*tier2Rate + float64(calls-tier2Cap)*tier3Rate
}

type line struct {
	key     string
	method  string
	status  int
	idem    string
	rt      float64
	counted bool // 按口径 C 是否计入
}

func parse(path string) ([]line, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []line
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(sc.Text(), "|")
		if len(p) != 7 {
			continue
		}
		st, _ := strconv.Atoi(p[4])
		rt, _ := strconv.ParseFloat(p[6], 64)
		// nginx 把空值写成 "-"，这里还原成空串
		norm := func(v string) string {
			if v == "-" {
				return ""
			}
			return v
		}
		out = append(out, line{key: norm(p[1]), method: p[2], status: st, idem: norm(p[5]), rt: rt})
	}
	return out, sc.Err()
}

func main() {
	path := "../gateway/api_access.log"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	lines, err := parse(path)
	if err != nil {
		fmt.Println("读日志失败：", err)
		os.Exit(1)
	}
	fmt.Printf("网关访问日志 %s，共 %d 行\n", path, len(lines))

	// 口径 C 的判定：2xx，且同一幂等键只认第一次。按日志顺序走一遍。
	seenIdem := map[string]bool{}
	ok2xx, ok2xxDedup := 0, 0
	byStatus := map[int]int{}
	for i := range lines {
		l := &lines[i]
		byStatus[l.status]++
		if l.status < 200 || l.status >= 300 {
			continue
		}
		ok2xx++
		if l.idem != "" {
			if seenIdem[l.idem] {
				continue // 同一幂等键的后续到达：客户重试，不重复收费
			}
			seenIdem[l.idem] = true
		}
		l.counted = true
		ok2xxDedup++
	}

	fmt.Println("\n=== 逐行看：哪些请求算“一次有效调用” ===")
	fmt.Printf("%-8s %-4s %-18s %-6s %s\n", "api_key", "状态", "幂等键", "耗时", "计入口径 C")
	for _, l := range lines {
		key := l.key
		if key == "" {
			key = "(无)"
		}
		mark := "不计"
		switch {
		case l.counted:
			mark = "计 1"
		case l.status >= 200 && l.status < 300:
			mark = "0（重复到达）"
		case l.status == 401:
			mark = "不计（没到后端）"
		case l.status == 429:
			mark = "不计（被限流）"
		}
		fmt.Printf("%-8s %-4d %-18s %-6.3f %s\n", key, l.status, l.idem, l.rt, mark)
	}

	sts := make([]int, 0, len(byStatus))
	for s := range byStatus {
		sts = append(sts, s)
	}
	sort.Ints(sts)
	detail := make([]string, 0, len(sts))
	for _, s := range sts {
		detail = append(detail, fmt.Sprintf("%d×%d", s, byStatus[s]))
	}

	fmt.Println("\n=== 同一份日志，三种口径 ===")
	fmt.Printf("状态码分布          : %s\n", strings.Join(detail, " "))
	fmt.Printf("口径 A 全部请求      : %d 次\n", len(lines))
	fmt.Printf("口径 B 只算 2xx      : %d 次\n", ok2xx)
	fmt.Printf("口径 C 2xx + 幂等去重: %d 次   ← 写进合同的就是这个\n", ok2xxDedup)

	// 按 api key 归账，用同一个口径 C
	perKey := map[string]int{}
	for _, l := range lines {
		if l.counted {
			perKey[l.key]++
		}
	}
	keys := make([]string, 0, len(perKey))
	for k := range perKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	fmt.Println("\n=== 按 api key 归账（口径 C）===")
	total := 0.0
	for _, k := range keys {
		b := bill(perKey[k])
		total += b
		fmt.Printf("%-6s %3d 次   账单 %.2f 元\n", k, perKey[k], b)
	}
	fmt.Printf("合计   %3d 次   账单 %.2f 元\n", ok2xxDedup, total)
	fmt.Println("\n本机这点调用量落在 100 万次免费额度内，所以账单是 0。")
	fmt.Println("口径的分歧不在金额，在次数：全部请求与口径 C 差一倍以上，乘上任何单价都差一倍以上。")
}
