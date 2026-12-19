// 20 条数据、每页 5 条、按 id 从大到小（等价于 created_at DESC, id DESC）。
// 对比：翻完第 1 页后插入/删除数据，offset 分页会重复或跳过，cursor 分页不会。
// 运行：go run ./paging
package main

import "fmt"

const pageSize = 5

func offsetPage(items []int, page int) []int {
	start := (page - 1) * pageSize
	if start >= len(items) {
		return nil
	}
	end := start + pageSize
	if end > len(items) {
		end = len(items)
	}
	return append([]int{}, items[start:end]...)
}

func cursorPage(items []int, after int) []int {
	out := []int{}
	for _, id := range items {
		if id < after {
			out = append(out, id)
			if len(out) == pageSize {
				break
			}
		}
	}
	return out
}

func base() []int {
	items := make([]int, 20)
	for i := range items {
		items[i] = 20 - i // [20 19 18 ... 1]
	}
	return items
}

func prepend(items []int, ids ...int) []int {
	return append(append([]int{}, ids...), items...)
}

func remove(items []int, gone ...int) []int {
	set := map[int]bool{}
	for _, id := range gone {
		set[id] = true
	}
	out := []int{}
	for _, id := range items {
		if !set[id] {
			out = append(out, id)
		}
	}
	return out
}

func last(items []int) int {
	if len(items) == 0 {
		return 0
	}
	return items[len(items)-1]
}

func contains(items []int, id int) bool {
	for _, x := range items {
		if x == id {
			return true
		}
	}
	return false
}

// duplicates 返回 page2 里与 page1 重复的 ID（保持 page2 顺序）。
func duplicates(page1, page2 []int) []int {
	out := []int{}
	for _, id := range page2 {
		if contains(page1, id) {
			out = append(out, id)
		}
	}
	return out
}

// skipped 返回本应出现在这一页窗口内（after 之后、lastShown 之前）、
// 仍存在于 items 中却不在 seen 里的 ID。
func skipped(items []int, after, lastShown int, seen ...[]int) []int {
	out := []int{}
	for _, id := range items {
		if id >= after || id <= lastShown {
			continue
		}
		found := false
		for _, page := range seen {
			if contains(page, id) {
				found = true
			}
		}
		if !found {
			out = append(out, id)
		}
	}
	return out
}

func main() {
	baseItems := base()
	page1 := offsetPage(baseItems, 1)
	fmt.Println("原始数据 = [20 19 18 ... 1]（共 20 条）")
	fmt.Println("第 1 页   =", page1, " 最后一条 = 16")

	a := prepend(baseItems, 21, 22, 23)
	aPage2 := offsetPage(a, 2)
	fmt.Println("A. offset + 第 1 页后插入 3 条（21,22,23）")
	fmt.Println("   第 2 页 =", aPage2)
	fmt.Println("   与第 1 页重复 =", duplicates(page1, aPage2), " 被跳过且仍存在 =", skipped(a, 16, last(aPage2), page1, aPage2))

	b := prepend(baseItems, 21, 22, 23, 24, 25)
	bPage2 := offsetPage(b, 2)
	fmt.Println("B. offset + 第 1 页后插入 5 条（等于页大小）")
	fmt.Println("   第 2 页 =", bPage2, " 与第 1 页完全相同 =", fmt.Sprint(bPage2) == fmt.Sprint(page1))

	c := remove(baseItems, 20, 19, 18)
	cPage2 := offsetPage(c, 2)
	fmt.Println("C. offset + 第 1 页后删除第 1 页上的 3 条（20,19,18）")
	fmt.Println("   第 2 页 =", cPage2)
	fmt.Println("   与第 1 页重复 =", duplicates(page1, cPage2), " 被跳过且仍存在 =", skipped(c, 16, last(cPage2), page1, cPage2))

	d := prepend(baseItems, 21, 22, 23)
	dPage2 := cursorPage(d, 16)
	fmt.Println("D. cursor（游标=第 1 页最后一条 16）+ 插入 3 条")
	fmt.Println("   第 2 页 =", dPage2, " 与第 1 页重复 =", duplicates(page1, dPage2), " 被跳过且仍存在 =", skipped(d, 16, last(dPage2), page1, dPage2))

	e := remove(baseItems, 20, 19, 18)
	ePage2 := cursorPage(e, 16)
	fmt.Println("E. cursor（游标=第 1 页最后一条 16）+ 删除第 1 页上的 3 条（20,19,18）")
	fmt.Println("   第 2 页 =", ePage2, " 与第 1 页重复 =", duplicates(page1, ePage2), " 被跳过且仍存在 =", skipped(e, 16, last(ePage2), page1, ePage2))
}
