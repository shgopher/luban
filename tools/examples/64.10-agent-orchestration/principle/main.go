package main

import "fmt"
import "os"
import "sort"
import "strings"
import "sync"

func main() {
	names := []string{"a", "b", "c"}
	steps := map[string]int{"a": 20, "b": 25, "c": 50} // 每 step 行一处 TODO
	record, _ := os.Create("task-record.log")          // 共享任务记录：只追加
	var mu sync.Mutex
	var wg sync.WaitGroup
	out := make([]string, len(names))
	for i, name := range names {
		wg.Add(1)
		go func(worker, name string, step, idx int) {
			defer wg.Done()
			mu.Lock()
			fmt.Fprintf(record, "claim %s %s\n", name, worker) // 先登记再干活
			mu.Unlock()
			hits := 0
			for n := step; n <= 200; n += step { // 子窗口扫 200 行，每 step 行命中一处 TODO
				hits++
			}
			out[idx] = fmt.Sprintf("%s: %d 处 TODO", name, hits) // 只回传 1 行
			mu.Lock()
			fmt.Fprintf(record, "done %s %s %d\n", name, worker, hits)
			mu.Unlock()
		}(fmt.Sprintf("worker-%d", i+1), name, steps[name], i)
	}
	wg.Wait()
	record.Close()
	fmt.Printf("主会话收到 %d 行:\n%s\n", len(out), strings.Join(out, "\n"))
	raw, _ := os.ReadFile("task-record.log")
	recs := strings.Split(strings.TrimSpace(string(raw)), "\n")
	sort.Strings(recs)
	fmt.Printf("共享记录 task-record.log（按任务名排序后）:\n%s\n", strings.Join(recs, "\n"))
}
