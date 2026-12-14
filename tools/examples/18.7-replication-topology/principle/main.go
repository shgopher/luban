// 18.7 原理版：同一份日志走三种复制拓扑，跳数、主库扇出、尾副本滞后怎么变。
// 输入固定：5 个副本、每跳 20ms、一条日志为 1 份。不依赖任何数据库。
package main

import (
	"fmt"
	"sort"
)

type edge struct{ from, to string }

type topology struct {
	name  string
	edges []edge
}

func main() {
	const hopMS = 20
	topos := []topology{
		{"星形", []edge{{"M", "R1"}, {"M", "R2"}, {"M", "R3"}, {"M", "R4"}, {"M", "R5"}}},
		{"链式", []edge{{"M", "R1"}, {"R1", "R2"}, {"R2", "R3"}, {"R3", "R4"}, {"R4", "R5"}}},
		{"树形", []edge{{"M", "A"}, {"M", "B"}, {"A", "A1"}, {"A", "A2"}, {"B", "B1"}}},
	}
	fmt.Printf("固定输入：副本 5 个，每跳 %dms，主库写一条日志算 1 份\n", hopMS)
	fmt.Println("拓扑  主库直发份数  尾副本跳数  尾副本滞后  全网发送份数")
	for _, t := range topos {
		masterCopies, tailHops, maxMS := 0, 0, 0
		arrival := map[string]int{"M": 0}
		for _, e := range t.edges {
			if e.from == "M" {
				masterCopies++
			}
		}
		// 最多迭代 5 轮：链式最长 5 跳，足以把所有副本算出来。
		for round := 0; round < 5; round++ {
			for _, e := range t.edges {
				if t0, ok := arrival[e.from]; ok {
					if t1, exists := arrival[e.to]; !exists || t0+hopMS < t1 {
						arrival[e.to] = t0 + hopMS
					}
				}
			}
		}
		nodes := make([]string, 0, len(arrival))
		for n := range arrival {
			if n != "M" {
				nodes = append(nodes, n)
			}
		}
		sort.Strings(nodes)
		for _, n := range nodes {
			if arrival[n] > maxMS {
				maxMS = arrival[n]
			}
		}
		tailHops = maxMS / hopMS
		fmt.Printf("%s      %d            %d          %dms        %d\n",
			t.name, masterCopies, tailHops, maxMS, len(t.edges))
		if t.name == "链式" || t.name == "树形" {
			fmt.Print("  到达时刻：")
			for _, n := range nodes {
				fmt.Printf("%s=%dms ", n, arrival[n])
			}
			fmt.Println()
		}
	}
}
