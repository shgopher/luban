package main

import "fmt"

// 德国 16 个州的缩写，编号 0..15；和 Prolog 那段用的是同一张地图。
var regions = []string{
	"SH", "MV", "HH", "HB", "NI", "ST", "BE", "BB",
	"SN", "NW", "HE", "TH", "RP", "SL", "BW", "BY",
}

// 相邻关系。它只是 Data：求解器不认识「州」，只认识「这两个编号不能同色」。
var adjacent = [][2]int{
	{0, 4}, {0, 2}, {0, 1},
	{2, 4}, {1, 4}, {1, 7},
	{4, 3}, {4, 7}, {4, 5}, {4, 11}, {4, 10}, {4, 9},
	{5, 7}, {5, 8}, {5, 11},
	{7, 6}, {7, 8},
	{9, 10}, {9, 12},
	{8, 11}, {8, 15},
	{12, 13}, {12, 10}, {12, 14},
	{10, 14}, {10, 11}, {10, 15},
	{11, 15}, {14, 15},
}

// solve 是「控制」：按 order 给的顺序逐个染色，冲突就换下一个颜色；
// 所有颜色都走不通就退回上一个州，撤销它，再换色。
func solve(idx int, order []int, palette, assign []string, tries, backtracks *int) bool {
	if idx == len(order) {
		return true
	}
	region := order[idx]
	for _, c := range palette {
		if conflict(region, c, assign) {
			continue
		}
		*tries++
		assign[region] = c
		if solve(idx+1, order, palette, assign, tries, backtracks) {
			return true
		}
		assign[region] = "" // 回溯：这一步是死路，撤销它
		*backtracks++
	}
	return false
}

// conflict 检查「把 region 染成 c」会不会和已经染好的邻居撞色。
func conflict(region int, c string, assign []string) bool {
	for _, e := range adjacent {
		if e[0] == region && assign[e[1]] == c {
			return true
		}
		if e[1] == region && assign[e[0]] == c {
			return true
		}
	}
	return false
}

func colorWith(palette []string, order []int) (assign []string, tries, backtracks int, ok bool) {
	assign = make([]string, len(regions))
	ok = solve(0, order, palette, assign, &tries, &backtracks)
	return assign, tries, backtracks, ok
}

func naturalOrder() []int {
	order := make([]int, len(regions))
	for i := range order {
		order[i] = i
	}
	return order
}

func reverseOrder() []int {
	order := make([]int, len(regions))
	for i := range order {
		order[i] = len(regions) - 1 - i
	}
	return order
}

func runColor() {
	four := []string{"红", "绿", "蓝", "黄"}
	three := []string{"红", "绿", "蓝"}

	assign, tries, backtracks, ok := colorWith(four, naturalOrder())
	fmt.Printf("四色：成功 = %v，尝试赋值 %d 次，回溯 %d 次\n", ok, tries, backtracks)
	for i, name := range regions {
		fmt.Printf("%s=%s ", name, assign[i])
	}
	fmt.Println()

	_, tries, backtracks, ok = colorWith(three, naturalOrder())
	fmt.Printf("三色·自然序：成功 = %v，尝试赋值 %d 次，回溯 %d 次\n", ok, tries, backtracks)

	_, tries, backtracks, ok = colorWith(three, reverseOrder())
	fmt.Printf("三色·逆序：  成功 = %v，尝试赋值 %d 次，回溯 %d 次\n", ok, tries, backtracks)
}
