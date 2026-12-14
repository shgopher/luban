package main

import "fmt"

type msg struct {
	id     string
	amount int
	marker bool
}

func main() {
	p0, local := 100, 0
	q := []msg{{"d1", 10, false}, {"d2", 20, false}}
	q = append(q, msg{id: "M", marker: true}, msg{"d3", 5, false})
	var inFlight []msg
	recorded := false
	for len(q) > 0 {
		m := q[0]
		q = q[1:]
		if m.marker {
			fmt.Printf("P1 收到 marker：本地状态=%d，此后到达记通道状态\n", local)
			recorded = true
			continue
		}
		if recorded {
			inFlight = append(inFlight, m)
			fmt.Printf("P1 记通道状态：%s=%d\n", m.id, m.amount)
			continue
		}
		local += m.amount
		fmt.Printf("P1 消费：%s=%d，本地状态=%d\n", m.id, m.amount, local)
	}
	channelSum := 0
	for _, m := range inFlight {
		channelSum += m.amount
	}
	fmt.Printf("核对：P0=%d + P1=%d + 通道=%d = %d\n", p0, local, channelSum, p0+local+channelSum)
}
