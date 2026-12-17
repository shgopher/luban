// 原理版：把一条 finding 从 diff 走到结论，只看三件事——在不在本 diff、
// 证据够不够、属于哪种范围。纯标准库、输入写死，给定同一组 finding 就得同一组判定。
package main

import "fmt"

type finding struct {
	id, sev, conf, evid, scope string
	inDiff                     bool
}

// classify 的优先级就是审查契约的优先级：越界的先停，没落点的先拒，
// 剩下的才看证据与范围。顺序写反，噪音就会挤掉真 blocker。
func classify(f finding) string {
	switch {
	case f.scope == "escalate":
		return "停上报"
	case !f.inDiff:
		return "拒绝(范围外)"
	case f.conf == "low" && f.evid == "unverified":
		return "拒绝(噪音)"
	case f.scope == "followup":
		return "跟进"
	case f.scope == "blocker" && f.evid == "measured":
		return "BLOCKER"
	default:
		return "建议"
	}
}

func main() {
	fs := []finding{
		{"F1", "high", "high", "measured", "blocker", true},
		{"F2", "medium", "low", "unverified", "blocker", true},
		{"F3", "high", "high", "inferred", "followup", true},
		{"F4", "critical", "high", "measured", "escalate", true},
		{"F5", "low", "high", "measured", "blocker", false},
	}
	count := map[string]int{}
	for _, f := range fs {
		d := classify(f)
		count[d]++
		fmt.Printf("%s [%s/%s/%s/%s] diff=%t -> %s\n",
			f.id, f.sev, f.conf, f.evid, f.scope, f.inDiff, d)
	}
	fmt.Printf("合计 BLOCKER=%d 跟进=%d 停上报=%d 拒绝=%d 建议=%d\n",
		count["BLOCKER"], count["跟进"], count["停上报"], count["拒绝"], count["建议"])
}
