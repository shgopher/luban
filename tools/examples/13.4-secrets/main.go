package main

import "fmt"

type client struct {
	id      int
	ttlLeft int // 轮换发生时，这份缓存还能用几秒
}

// 每个客户端每秒请求一次。缓存到期前用 k1，到期后用 k2。
// acceptOld=false 模拟服务端只认新 key；true 模拟双密钥并存。
func failures(cs []client, seconds int, acceptOld bool) int {
	total := 0
	for _, c := range cs {
		for s := 1; s <= seconds; s++ {
			key := "k1"
			if s > c.ttlLeft {
				key = "k2"
			}
			if key == "k1" && !acceptOld {
				total++
			}
		}
	}
	return total
}

func main() {
	var cs []client
	sum := 0
	for i := 1; i <= 10; i++ {
		cs = append(cs, client{id: i, ttlLeft: i})
		sum += i
	}
	fmt.Printf("缓存旧凭证的剩余 TTL 之和：%d 秒\n", sum)
	for _, m := range []struct {
		name      string
		acceptOld bool
	}{
		{"单密钥：旧 key 立即下线", false},
		{"双密钥：旧 key 保留 20 秒", true},
	} {
		fail := failures(cs, 20, m.acceptOld)
		fmt.Printf("%s：%d/%d 次鉴权失败\n", m.name, fail, len(cs)*20)
	}
}
