// racepair：原理版场景一的真实版本——G1 写 x，G2 读 x，中间没有任何同步。
// 用 go run -race ./racepair 跑，会看到一条 WARNING: DATA RACE。
package main

import "sync"

var x int

func main() {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); x = 1 }() // G1 写 x
	go func() { defer wg.Done(); _ = x }() // G2 读 x，和 G1 之间没有 happens-before 边
	wg.Wait()
}