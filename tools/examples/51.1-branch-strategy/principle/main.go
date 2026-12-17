package main

// 原理版：把「分支寿命」折算成「返工机时」的最小模型。
// 输入是冲突数随挂着天数变化的表（来自 tools/examples/51.1-branch-strategy/production 的真实 git 实验），
// 加上两条可替换的假设：单次冲突 15 分钟、每次 rebase 固定 5 分钟。
// 不连 git、不联网，go run 就能走完整条账。

import "fmt"

// conflictsByAge：真实 git 实验里「分支挂 D 天，合并时的冲突文件数」。
// 键是天数，值是冲突文件数；这张表是本书示例约定的合成仓库实测，不是任何生产仓库的统计。
var conflictsByAge = map[int]int{1: 0, 2: 1, 3: 1, 5: 2, 10: 2, 20: 6}

// conflictsFor：表里没有的天数取最接近的那一行，作为估算。
func conflictsFor(age int) int {
	if v, ok := conflictsByAge[age]; ok {
		return v
	}
	best, bd := 0, 1<<30
	for k, v := range conflictsByAge {
		d := k - age
		if d < 0 {
			d = -d
		}
		if d < bd {
			best, bd = v, d
		}
	}
	return best
}

// 两个可替换的假设，不是实测值：换上你团队的数字，结论形状不变。
const minutesPerConflict = 15.0
const minutesPerRebase = 5.0

func avg(xs []int) float64 {
	s := 0
	for _, x := range xs {
		s += x
	}
	return float64(s) / float64(len(xs))
}

// perPR：一个 PR 的返工分钟 = 冲突数×15 + 一次 rebase×5，再对这组 PR 取平均。
func perPR(ages []int) float64 {
	t := 0.0
	for _, a := range ages {
		t += float64(conflictsFor(a))*minutesPerConflict + minutesPerRebase
	}
	return t / float64(len(ages))
}

func main() {
	const prsPerMonth = 12 * 2 * 21 // 12 人 × 每天 2 个 PR × 21 个工作日 = 504

	short := []int{1, 1, 1, 1, 2, 1, 1, 2, 1, 1, 1, 2}      // 主干开发：多数当天合，少数隔夜
	long := []int{1, 2, 5, 10, 10, 10, 20, 5, 3, 10, 2, 20} // 半年没清理的长分支

	fmt.Println("conflicts-by-age：", "1d=0 2d=1 3d=1 5d=2 10d=2 20d=6")
	fmt.Println("assumptions     ：", "15 min/conflict + 5 min/rebase, 504 PR/month")
	for _, c := range []struct {
		name string
		ages []int
	}{{"trunk-based(<2d)", short}, {"long-lived(~1w+)", long}} {
		p := perPR(c.ages)
		fmt.Printf("%-18s avg-age=%4.1fd  rework/PR=%4.0fmin  PRs=%d  -> %4.0f h/month\n",
			c.name, avg(c.ages), p, prsPerMonth, p*prsPerMonth/60)
	}
	diff := perPR(long) - perPR(short)
	fmt.Printf("gap = %.0f person-hours/month (approx %.1f FTE, 168h/month)\n",
		diff*prsPerMonth/60, diff*prsPerMonth/60/168)
}
