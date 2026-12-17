//go:build unit

package pyramid

import "testing"

// 单元测试层：只验证 Total 这个纯函数，毫秒级、无外部依赖、可重复。
// 用 //go:build unit 打标签，CI 第一阶段用 -tags=unit 只跑这一批。
func TestTotalUnit(t *testing.T) {
	cases := []struct {
		unit, qty, want int
	}{
		{1000, 1, 1000},  // 单件
		{1000, 2, 2000},  // 两件不打折
		{1000, 3, 2700},  // 满三件 9 折：3000*9/10
		{1000, 5, 4500},  // 5000*9/10
		{1000, 0, 0},     // 数量非法
		{-1, 2, 0},       // 单价非法
	}
	for _, c := range cases {
		if got := Total(c.unit, c.qty); got != c.want {
			t.Errorf("Total(%d,%d)=%d, want %d", c.unit, c.qty, got, c.want)
		}
	}
}
