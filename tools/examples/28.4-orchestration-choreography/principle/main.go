// 28.4 原理版：durable timer 与在途实例版本钉住，纯标准库，可 go run。
package main

import "fmt"

// 流程定义按版本存。v2 在「扣款」前插入一个人工审批节点。
var flows = map[int][]string{
	1: {"预留库存", "扣款", "发货"},
	2: {"预留库存", "主管审批", "扣款", "发货"},
}

// durableTimer 把到期时刻写进持久化存储（生产版换成 Redis ZSET）。
type durableTimer struct{ store map[string]int }

func (d durableTimer) set(key string, at int) { d.store[key] = at }
func (d durableTimer) due(at int) []string {
	var out []string
	for k, v := range d.store {
		if v <= at {
			out = append(out, k)
		}
	}
	return out
}

func main() {
	state := durableTimer{store: map[string]int{}}
	memTimer := 3 // 内存定时器：进程重启就没了
	state.set("stop-1:审批", 3)
	fmt.Println("t=0  审批定时器：写持久化 store[t=3]，同时放内存 timer[t=3]")

	memTimer = 0 // 模拟进程重启
	fmt.Printf("t=1  进程重启：内存 timer=%d（丢了）；store 里仍有 t=3\n", memTimer)
	fmt.Printf("t=3  扫持久化 store 到期项：%v → 触发审批超时升级\n", state.due(3))

	verA, stepA := 1, 1 // 实例 A 用 v1 启动，已完成第 1 步
	fmt.Println("t=3  实例 A 钉住 v1 启动，已完成「预留库存」；此时定义升级为 v2")
	fmt.Printf("t=4  实例 A 仍按 v1 走下一步：%s（不会被插入 v2 的主管审批）\n", flows[verA][stepA])
	fmt.Printf("t=4  新实例 B 按 v2 走第一步：%s\n", flows[2][0])
}
