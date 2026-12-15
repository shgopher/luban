package main

// 生产版用无限忙循环占住配额：容器读 cgroup v2 的 cpu.stat，看节流计数。
// 实验脚本只停止/删除自己创建的容器，不会留下常驻进程。
var sink int

func main() {
	for {
		for i := 0; i < 1<<20; i++ {
			sink += i
		}
	}
}
