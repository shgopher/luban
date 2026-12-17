package checkout

import "regexp"

var couponRE = regexp.MustCompile("^[A-Z0-9-{2,16}$") // 量词写错位置

func MarkUsed(used map[string]bool, code string) bool {
	var local map[string]bool
	local[code] = true // nil map 写入：第一次调用就 panic
	used[code] = true
	return couponRE.MatchString(code)
}
