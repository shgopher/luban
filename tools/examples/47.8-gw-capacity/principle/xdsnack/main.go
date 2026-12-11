// 控制面把配置送到数据面，有两种做法：轮询全量（拉到什么用什么）和 SotW + NACK（校验失败就拒）。
// 这个程序把两者的差别数出来：同一份坏配置，几个实例会把它装进内存。
package main

import (
	"errors"
	"fmt"
)

type Config struct {
	Version string
	Routes  []string
}

// 数据面自己的校验：前缀必须以 / 开头、不能重复。重复的两条同前缀，命中哪条说不准。
func validate(c Config) error {
	if len(c.Routes) == 0 {
		return errors.New("路由为空")
	}
	seen := map[string]bool{}
	for _, r := range c.Routes {
		if r == "" || r[0] != '/' {
			return fmt.Errorf("路由 %q 不以 / 开头", r)
		}
		if seen[r] {
			return fmt.Errorf("路由 %q 重复", r)
		}
		seen[r] = true
	}
	return nil
}

// 数据面：内存里当前装的那一版，以及它上报给控制面的结果。
type dataPlane struct {
	id      string
	current Config
	acks    []string
	nacks   []string
}

// 模式一：轮询。每轮把控制面的当前版本整份拉下来，装上就用，不做校验。
func pollAll(planes []*dataPlane, versions []Config) {
	for _, v := range versions {
		for _, p := range planes {
			p.current = v
			p.acks = append(p.acks, v.Version)
		}
	}
}

// 模式二：SotW 推送。控制面推一版（带 nonce），数据面校验通过回 ACK，失败回 NACK。
// 收到 NACK，控制面就停在这一版，不再往下推。
func pushSotW(planes []*dataPlane, versions []Config) (stoppedAt string, nonce int) {
	lastGood := ""
	for _, v := range versions {
		nonce++
		rejected := 0
		for _, p := range planes {
			if err := validate(v); err != nil {
				p.nacks = append(p.nacks, fmt.Sprintf("%s(nonce=%d): %v", v.Version, nonce, err))
				rejected++
				continue
			}
			p.current = v
			p.acks = append(p.acks, v.Version)
		}
		if rejected > 0 {
			return lastGood, nonce // 一版被拒，整个发布停在这里
		}
		lastGood = v.Version
	}
	return lastGood, nonce
}

func main() {
	// 控制面准备推三版：前两版合法，第三版把 /api 写了两遍
	versions := []Config{
		{Version: "v1", Routes: []string{"/api"}},
		{Version: "v2", Routes: []string{"/api", "/api/v2"}},
		{Version: "v3", Routes: []string{"/api", "/api/v2", "/api"}},
	}
	const instances = 3

	fmt.Println("控制面要推 3 版：v1、v2、v3（v3 里 /api 出现两次）")

	// 模式一
	var polled []*dataPlane
	for i := 0; i < instances; i++ {
		polled = append(polled, &dataPlane{id: fmt.Sprintf("gw-%d", i+1)})
	}
	pollAll(polled, versions)
	bad := 0
	for _, p := range polled {
		if p.current.Version == "v3" {
			bad++
		}
	}
	fmt.Printf("轮询：%d/%d 个实例把 v3 装进了内存——坏配置在 5 秒内扩散到全部实例\n", bad, len(polled))

	// 模式二
	var pushed []*dataPlane
	for i := 0; i < instances; i++ {
		pushed = append(pushed, &dataPlane{id: fmt.Sprintf("gw-%d", i+1)})
	}
	stoppedAt, nonce := pushSotW(pushed, versions)
	bad = 0
	for _, p := range pushed {
		if p.current.Version == "v3" {
			bad++
		}
	}
	nackTotal := 0
	for _, p := range pushed {
		nackTotal += len(p.nacks)
	}
	fmt.Printf("SotW：%d/%d 个实例接受了 v3；控制面停在 %s，收到 %d 个 NACK（最后一个 nonce=%d）\n",
		bad, len(pushed), stoppedAt, nackTotal, nonce)
	fmt.Printf("数据面当前版本：gw-1=%s gw-2=%s gw-3=%s\n",
		pushed[0].current.Version, pushed[1].current.Version, pushed[2].current.Version)
	fmt.Printf("NACK 内容：%s\n", pushed[0].nacks[len(pushed[0].nacks)-1])
}
