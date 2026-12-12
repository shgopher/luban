// 两阶段提交的最小现场：协调者没发出第二条命令前，参与者只能挂着。
// go run 2pc-sim.go 即可运行，不依赖外部组件。
package main

import "fmt"

type participant struct {
	name  string
	state string // empty / prepared / committed
}

func (p *participant) prepare() string {
	p.state = "prepared" // 已经把改动写好、锁住，但还没对外生效
	return p.name + ": PREPARED（改动写好了，等你一句话）"
}

func (p *participant) commit() string {
	p.state = "committed"
	return p.name + ": COMMITTED"
}

func main() {
	a := &participant{name: "订单库"}
	b := &participant{name: "账户库"}
	fmt.Println("阶段一：协调者逐个问「能提交吗」")
	fmt.Println(a.prepare())
	fmt.Println(b.prepare())

	fmt.Println("协调者在阶段二开始前崩溃了——两条命令都没发出")
	fmt.Printf("此时状态：%s=%s, %s=%s\n", a.name, a.state, b.name, b.state)
	fmt.Println("参与者的选择：既不能自己提交（另一个可能失败），也不能自己回滚（另一个可能已提交），只能等")

	fmt.Println("恢复后协调者重放 COMMIT")
	fmt.Println(a.commit())
	fmt.Println(b.commit())
}
