package main

import "fmt"

type note struct {
	kind      string // cmd = 命令，evt = 领域事件
	aggregate string // 聚合名；空表示没有归属
}

func main() {
	wall := []note{
		{"cmd", "Order"}, {"evt", "Order"},
		{"cmd", "Stock"}, {"evt", "Stock"}, {"evt", ""},
	}
	cmds, evts, orphan := 0, 0, 0
	for _, n := range wall {
		switch n.kind {
		case "cmd":
			cmds++
		case "evt":
			evts++
			if n.aggregate == "" {
				orphan++
			}
		}
	}
	fmt.Printf("命令 %d，事件 %d，命令/事件 %.2f，无聚合事件 %d\n",
		cmds, evts, float64(cmds)/float64(evts), orphan)
}
