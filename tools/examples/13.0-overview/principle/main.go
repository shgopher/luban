// 13.0 概论的五笔整数账：只用标准库，输入写死，不联网、不取时间、不用随机数。
// 五组数分别对应：减面、抗量、检查、凭证、基线。
package main

import "fmt"

func main() {
	// [1] 减面：20 条候选可达路径，白名单只留 5 条。
	paths := []string{
		"net->waf:443", "net->waf:80", "net->ssh:22", "net->admin:8080",
		"net->db:3306", "net->redis:6379", "net->metrics:9090", "net->etcd:2379",
		"ops->waf:443", "ops->ssh:22", "ops->admin:8080", "ops->db:3306",
		"ops->redis:6379", "ops->metrics:9090", "ops->etcd:2379", "app->db:3306",
		"app->redis:6379", "app->etcd:2379", "app->metrics:9090", "ci->admin:8080",
	}
	allow := map[string]bool{
		"net->waf:443": true, "net->waf:80": true, "ops->ssh:22": true,
		"app->db:3306": true, "app->redis:6379": true,
	}
	blocked := 0
	for _, p := range paths {
		if !allow[p] {
			blocked++
		}
	}
	fmt.Printf("[1] 减面：%d 条可达路径，白名单 %d 条，砍掉 %d 条（%d%%）\n",
		len(paths), len(allow), blocked, blocked*100/len(paths))

	// [2] 抗量：容量 1000 份，攻击 1200 份、正常 300 份同时到。
	// 不清洗按占比公平分；清洗掉 1100 份攻击后重算余量。
	capacity, attack, normal, scrubbed := 1000, 1200, 300, 1100
	naive := normal * capacity / (attack + normal)
	residual := attack - scrubbed
	spare := capacity - residual - normal
	fmt.Printf("[2] 抗量：容量 %d，攻击 %d + 正常 %d -> 不清洗正常到达 %d/%d；清洗 %d 后正常到达 %d/%d，余量 %d\n",
		capacity, attack, normal, naive, normal, scrubbed, normal, normal, spare)

	// [3] 检查：100 条请求，20 条攻击 + 80 条正常；两版规则各扫一遍。
	type req struct {
		attack   bool
		naiveHit bool
		tunedHit bool
	}
	var reqs []req
	for i := 0; i < 20; i++ {
		reqs = append(reqs, req{attack: true, naiveHit: i < 16, tunedHit: i < 19})
	}
	for i := 0; i < 80; i++ {
		reqs = append(reqs, req{attack: false, naiveHit: i < 4, tunedHit: i == 0})
	}
	for _, version := range []string{"naive", "tuned"} {
		trueBlock, falseBlock, leak := 0, 0, 0
		for _, r := range reqs {
			hit := r.naiveHit
			if version == "tuned" {
				hit = r.tunedHit
			}
			switch {
			case hit && r.attack:
				trueBlock++
			case hit && !r.attack:
				falseBlock++
			case !hit && r.attack:
				leak++
			}
		}
		fmt.Printf("[3] 检查：%s 版拦 %d 条（真攻击 %d / 误报 %d），漏 %d 条攻击\n",
			version, trueBlock+falseBlock, trueBlock, falseBlock, leak)
	}

	// [4] 凭证：10 个客户端每秒各请求 1 次，共 10 秒；第 5 秒轮换密钥。
	clients, seconds, rotateAt := 10, 10, 5
	singleFail, dualFail := 0, 0
	for t := 0; t < seconds; t++ {
		for c := 0; c < clients; c++ {
			// 单密钥：旧钥匙在第 5 秒被撤销，客户端还没拿到新的。
			if t >= rotateAt {
				singleFail++
			}
			// 双凭证：新钥匙提前发放，新旧重叠期内两把都能用。
			_ = c
		}
	}
	fmt.Printf("[4] 凭证：单密钥轮换 %d 客户端×%d 秒=%d/%d 失败；双凭证重叠 %d/%d 失败\n",
		clients, seconds-rotateAt, singleFail, clients*seconds, dualFail, clients*seconds)

	// [5] 基线：12 台主机 × 8 项 = 96 格；12 格坏配置，抽查 12 格只撞见 3 格。
	bad := map[[2]int]bool{
		{0, 0}: true, {0, 5}: true, {1, 1}: true, {2, 2}: true,
		{3, 3}: true, {4, 4}: true, {5, 5}: true, {6, 6}: true,
		{7, 7}: true, {8, 0}: true, {9, 1}: true, {10, 2}: true,
	}
	sample := 0
	for _, cell := range [][2]int{{0, 0}, {0, 1}, {0, 2}, {0, 3}, {0, 4}, {0, 5}, {0, 6}, {0, 7}, {1, 0}, {1, 1}, {1, 2}, {1, 3}} {
		if bad[cell] {
			sample++
		}
	}
	fixed := 0
	for cell := range bad {
		if bad[cell] {
			fixed++
		}
	}
	fmt.Printf("[5] 基线：%d 台×%d 项=%d 格，抽查 %d 格命中 %d 处，全量命中 %d 处，修复后 %d/%d 坏格\n",
		12, 8, 12*8, 12, sample, fixed, fixed-fixed, 12*8)
}
