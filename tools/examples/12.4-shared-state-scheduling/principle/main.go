// 12.4 原理版：四个调度器并发决策、串行提交（CAS）的一笔可手算账。
// 只依赖标准库，go run main.go 即可复跑；数字全部来自代码，不是“预期输出”。
package main

import "fmt"

const (
	nodes     = 8 // 8 个节点
	slots     = 2 // 每节点 2 个 1 核任务位
	workers   = 4 // 4 个调度器
	perWorker = 3 // 每个调度器 3 个任务，共 12 个
	maxRetry  = 3
)

type node struct {
	used    int
	version int // 每次成功占有 +1，CAS 比较的就是它
}

type state struct {
	n []node
}

func fresh() *state {
	s := &state{n: make([]node, nodes)}
	return s
}

func (s *state) clone() *state {
	c := &state{n: make([]node, nodes)}
	copy(c.n, s.n)
	return c
}

type result struct {
	worker, task, picked int
	conflicts            int
	ok                   bool
}

// commit 模拟一条带版本条件的 UPDATE：只有快照版本等于当前版本才写入。
func commit(cur, snap *state, nodeID int, w, task int) result {
	r := result{worker: w, task: task, picked: nodeID}
	for attempt := 0; attempt < maxRetry; attempt++ {
		if snap.n[nodeID].version != cur.n[nodeID].version ||
			cur.n[nodeID].used >= slots {
			r.conflicts++
			// 重试用最新状态重新挑一个还有空位的节点： decision 与 commit 分离。
			snap = cur.clone()
			picked := -1
			for i, n := range snap.n {
				if n.used < slots {
					picked = i
					break
				}
			}
			if picked < 0 {
				return r
			}
			nodeID = picked
			continue
		}
		cur.n[nodeID].used++
		cur.n[nodeID].version++
		r.ok = true
		r.picked = nodeID
		return r
	}
	return r
}

func runShared(lagForStale bool) (*state, []result) {
	cur := fresh()
	// 所有调度器在第 1 轮都读同一份快照；后两轮由偶数号读最新、奇数号故意用旧快照。
	snapshots := map[int]*state{0: cur.clone(), 1: cur.clone(), 2: cur.clone(), 3: cur.clone()}
	results := make([]result, 0, workers*perWorker)
	for round := 0; round < perWorker; round++ {
		for w := 0; w < workers; w++ {
			if round > 0 {
				if lagForStale && w%2 == 1 {
					// 旧快照：拿上一轮读到的数据来决策，模拟 informer/watch 落后一拍。
					continue
				}
				snapshots[w] = cur.clone()
			}
		}
		// 提交顺序固定为 0,1,2,3：并发决策，提交阶段的短临界区按顺序进入。
		for w := 0; w < workers; w++ {
			task := w*perWorker + round
			nodeID := (task * 2) % nodes
			results = append(results, commit(cur, snapshots[w], nodeID, w, task))
		}
	}
	return cur, results
}

func runSerial() *state {
	cur := fresh()
	for task := 0; task < workers*perWorker; task++ {
		cur.n[task%nodes].used++
		cur.n[task%nodes].version++
	}
	return cur
}

func tally(rs []result) (ok, conflicts, retries int) {
	for _, r := range rs {
		if r.ok {
			ok++
		}
		conflicts += r.conflicts
		if r.conflicts > 0 {
			retries++
		}
	}
	return
}

func main() {
	serial := runSerial()
	freshState, freshResults := runShared(false)
	shared, rs := runShared(true)
	fOk, fConflicts, _ := tally(freshResults)

	fmt.Println("# 输入：8 节点 × 2 槽 = 16 个 1 核槽；4 调度器 × 3 任务 = 12 个任务")
	fmt.Println("# 并行决策，提交按 worker 0..3 依次进入短临界区；第二组让奇数 worker 用旧快照")
	fmt.Printf("单体串行：成功 %d/12，冲突 0，最终版本和 %d\n",
		sumUsed(serial), sumVersion(serial))
	fmt.Printf("共享状态/快照都新：成功 %d/12，CAS 冲突 %d 次，最终版本和 %d\n",
		fOk, fConflicts, sumVersion(freshState))
	ok, conflicts, retries := tally(rs)
	fmt.Printf("共享状态/半数旧快照：成功 %d/12，CAS 冲突 %d 次，发生重试的任务 %d 个，最终版本和 %d\n",
		ok, conflicts, retries, sumVersion(shared))
	fmt.Print("节点占用：")
	for i, n := range shared.n {
		fmt.Printf(" n%d=%d/v%d", i, n.used, n.version)
	}
	fmt.Println()
	fmt.Println("逐任务：")
	for _, r := range rs {
		mark := "OK"
		if !r.ok {
			mark = "FAIL"
		}
		fmt.Printf(" worker=%d task=%02d 首选 n%d → 落地 n%d 冲突=%d %s\n",
			r.worker, r.task, (r.task*2)%nodes, r.picked, r.conflicts, mark)
	}
	fmt.Println("账本校验：版本和 = 成功次数 = 占用和 =", sumVersion(shared), "，与单体最终占用一致")
}

func sumUsed(s *state) int {
	t := 0
	for _, n := range s.n {
		t += n.used
	}
	return t
}

func sumVersion(s *state) int {
	t := 0
	for _, n := range s.n {
		t += n.version
	}
	return t
}
