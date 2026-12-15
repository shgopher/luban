package main

import "fmt"

// 固定输入、无网络、无时间、无随机数：同一份代码在 macOS 与 Ubuntu 输出逐字一致。
func main() {
	fmt.Println("【ARP】10.0.0.1 已知目标 IP 10.0.0.2，帧头目标 MAC 不能空")
	fmt.Println("请求：ff:ff:ff:ff:ff:ff who-has 10.0.0.2 tell 10.0.0.1")
	fmt.Println("应答：02:00:00:00:00:02 is-at 10.0.0.2")
	cache := map[string]string{"10.0.0.2": "02:00:00:00:00:02"}
	fmt.Printf("缓存：%s -> %s\n", "10.0.0.2", cache["10.0.0.2"])

	fmt.Println("\n【交换机】学习的是源 MAC 与入端口，不是目标 MAC")
	table := map[string]int{}
	table["02:00:00:00:00:01"] = 1
	fmt.Println("收到 02:00:00:00:00:01 from port 1 -> 学习 port 1")
	dst := "02:00:00:00:00:02"
	if port, ok := table[dst]; ok {
		fmt.Printf("发往 %s：命中 port %d\n", dst, port)
	} else {
		fmt.Println("发往 " + dst + "：转发表无条目 -> 泛洪 port 2,3")
	}
	table[dst] = 2
	fmt.Printf("收到 %s from port 2 -> 学习 port 2\n", dst)
	if port, ok := table[dst]; ok {
		fmt.Printf("再次发往 %s：命中 port %d\n", dst, port)
	}

	fmt.Println("\n【VLAN】802.1Q TAG 固定四字节：TPID + TCI")
	tag := []byte{0x81, 0x00, 0x00, 0x0a}
	tpid := uint16(tag[0])<<8 | uint16(tag[1])
	tci := uint16(tag[2])<<8 | uint16(tag[3])
	vid := tci & 0x0fff
	fmt.Printf("TAG=%02x%02x%02x%02x TPID=0x%04x TCI=0x%04x VID=%d\n",
		tag[0], tag[1], tag[2], tag[3], tpid, tci, vid)
	fmt.Println("VID=10：TCI 低 12 位 0x00a，十进制 10")

	fmt.Println("\n【STP】Priority Vector 从左到右比小")
	vectors := [][4]int{
		{32768, 0, 0x0a, 1}, // 根桥自己
		{32768, 1, 0x0b, 1}, // 根相同，开销 1 > 0，输
		{32769, 0, 0x0c, 1}, // 优先级 32769 > 32768，输
	}
	best := vectors[0]
	for _, v := range vectors[1:] {
		smaller := false
		for i := range v {
			if v[i] < best[i] {
				smaller = true
				break
			}
			if v[i] > best[i] {
				break
			}
		}
		if smaller {
			best = v
		}
	}
	fmt.Printf("选出的根桥向量：[%d %d %d %d]\n", best[0], best[1], best[2], best[3])
}
