// 原理版：同一批请求，三种防线各放多少人过去。无时间、无随机数，两端输出逐字一致。
package main

import "fmt"

type r struct {
	ip     string
	seq    int
	attack bool
}

func main() {
	var rs []r
	a, n := 0, 0
	for i := 1; i <= 1000; i++ {
		if i%5 != 0 { // 每 5 个请求 4 攻 1 正，得到整数 800/200
			a++
			rs = append(rs, r{fmt.Sprintf("198.51.100.%d", a%200), a, true}) // 200 个攻击 IP 各来 4 次
		} else {
			n++
			rs = append(rs, r{fmt.Sprintf("203.0.113.%d", n), n, false})
		}
	}
	fmt.Println("输入: 1000 请求 = 800 攻击(200 IP x 4) + 200 正常(200 IP x 1)")
	fmt.Println("策略\t攻击放行\t正常放行\t误杀\t攻击放行率")
	show := func(name string, allow func(r) bool) {
		ap, np, fk := 0, 0, 0
		for _, x := range rs {
			if !allow(x) {
				if !x.attack {
					fk++
				}
				continue
			}
			if x.attack {
				ap++
			} else {
				np++
			}
		}
		fmt.Printf("%s\t%d\t%d\t%d\t%.2f%%\n", name, ap, np, fk, float64(ap)/800*100)
	}
	show("不设防", func(r r) bool { return true })
	seen := map[string]int{}
	show("按IP限流(阈值5)", func(x r) bool { seen[x.ip]++; return seen[x.ip] <= 5 })
	quota := 0
	show("接口配额950+人机校验", func(x r) bool {
		quota++
		if quota > 950 {
			return false
		} // 先按接口总量挡住超出容量的部分
		if x.attack {
			return x.seq%100 == 0
		} // 少数攻击带了有效凭证
		return x.seq%100 != 0 // 少数正常用户被挑战误判
	})
	fmt.Println("手算: 前950个=190轮x(4攻+1正)=760攻+190正; 攻击序号100..700共7个过校验; 正常序号100误杀1; 配额外误杀10")
}
