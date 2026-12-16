package main

import "fmt"

// ladder 按 iptables 的 probability 阶梯把连接分给各 Endpoint：
// 每条规则从「剩余连接」里拿走 frac[0]/frac[1]。返回各规则命中数与漏掉的条数。
func ladder(total int, fracs [][2]int) ([]int, int) {
	out := make([]int, len(fracs))
	left := total
	for i, f := range fracs {
		hit := left * f[0] / f[1]
		out[i] = hit
		left -= hit
	}
	return out, left
}

func main() {
	// 账1：27 条新连接、3 个就绪 Endpoint；正确阶梯是 1/3 → 1/2 → 余下全部
	good, goodLeft := ladder(27, [][2]int{{1, 3}, {1, 2}, {1, 1}})
	bad, badLeft := ladder(27, [][2]int{{1, 3}, {1, 3}, {1, 3}})
	fmt.Println("账1 27 条新连接，3 个 Endpoint（整数取整）")
	fmt.Printf("正确阶梯 1/3 → 1/2 → 余下: A=%d B=%d C=%d 漏掉=%d\n",
		good[0], good[1], good[2], goodLeft)
	fmt.Printf("三条全写 1/3:            A=%d B=%d C=%d 漏掉=%d\n",
		bad[0], bad[1], bad[2], badLeft)

	// 账2：selector 选中 3 个 Pod，只把 readiness 通过的放进 EndpointSlice
	pods := []struct {
		name  string
		ip    string
		ready bool
	}{
		{"web-a", "10.244.0.5", true},
		{"web-b", "10.244.0.6", false},
		{"web-c", "10.244.0.7", true},
	}
	ready := []string{}
	for _, p := range pods {
		if p.ready {
			ready = append(ready, p.ip+":80")
		}
	}
	split, _ := ladder(12, [][2]int{{1, 2}, {1, 1}})
	fmt.Println("账2 selector 选中 3 个 Pod，其中 web-b 未就绪")
	fmt.Printf("EndpointSlice: %v\n", ready)
	fmt.Printf("12 条连接: A=%d B=%d C=0（web-b 不在名单里）\n", split[0], split[1])
}
