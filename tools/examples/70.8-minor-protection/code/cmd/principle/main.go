// 原理版：年龄分档 → 内容分级过滤 → 时长额度 → 消费上限 → 私信限制 → 家长绑定。
// 只用 Go 标准库，go run ./cmd/principle 直接跑。
package main

import "fmt"

type user struct {
	id        string
	age       int
	youthMode bool
}

type content struct {
	id     int
	title  string
	rating int // 0 全年龄，7 七岁+，12 十二岁+，16 十六岁+，18 十八岁+
}

// 分档：14 岁以下儿童最多看 7+，14-17 青少年最多看 12+，18 岁及以上不限
func maxRating(age int, youth bool) int {
	if age < 14 {
		return 7
	}
	if age < 18 || youth {
		return 12
	}
	return 18
}

func main() {
	child := user{"u301", 11, true}
	teen := user{"u302", 16, true}
	adult := user{"u303", 26, false}

	// 1. 内容分级过滤：按允许的最高级别过滤 feed
	items := []content{
		{1, "儿童手工", 0}, {2, "科普动画", 7}, {3, "历史故事", 12},
		{4, "悬疑推理", 16}, {5, "成人向讨论", 18},
	}
	for _, u := range []user{child, teen, adult} {
		limit := maxRating(u.age, u.youthMode)
		n := 0
		for _, it := range items {
			if it.rating <= limit {
				n++
			}
		}
		fmt.Printf("feed %s age=%d youth=%v maxRating=%d 可见=%d 条\n", u.id, u.age, u.youthMode, limit, n)
	}

	// 2. 时长额度：一天 5 分钟，7 次请求每次 1 分钟，只有前 5 次放行
	budget, used := 5, 0
	allow, deny := 0, 0
	for i := 0; i < 7; i++ {
		if used+1 <= budget {
			used += 1
			allow++
		} else {
			deny++
		}
	}
	fmt.Printf("时长：budget=%d 7 次请求 allow=%d deny=%d used=%d\n", budget, allow, deny, used)

	// 3. 消费上限：月限额 80，连续三次各 30 元，前两次成功、第三次拒绝
	limit, spent := 80, 0
	spendOK, spendNo := 0, 0
	for i := 0; i < 3; i++ {
		if spent+30 <= limit {
			spent += 30
			spendOK++
		} else {
			spendNo++
		}
	}
	fmt.Printf("消费：limit=%d 三次 30 元 成功=%d 拒绝=%d 已用=%d 剩余=%d\n", limit, spendOK, spendNo, spent, limit-spent)

	// 4. 私信限制：青少年模式下不能给陌生人发私信
	canDM := func(u user) bool { return !u.youthMode }
	fmt.Printf("私信：child=%v adult=%v\n", canDM(child), canDM(adult))

	// 5. 家长绑定：绑定码只能用一次，重复使用失败
	codes := map[string]bool{"G-8F2K": true}
	bind := func(code string) bool {
		if !codes[code] {
			return false
		}
		delete(codes, code) // 一次性：成功后从可用集合删除
		return true
	}
	fmt.Printf("家长绑定：first=%v second=%v\n", bind("G-8F2K"), bind("G-8F2K"))
}