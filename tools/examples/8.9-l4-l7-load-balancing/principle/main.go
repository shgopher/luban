package main

import (
	"fmt"
	"math/rand"
)

type backend struct{ conns int }

// 每条连接等概率重连，所以源后端按当前连接数加权被抽中。
func pickSource(bs []*backend, total int, rnd *rand.Rand) int {
	r := rnd.Intn(total)
	acc := 0
	for i, b := range bs {
		acc += b.conns
		if r < acc {
			return i
		}
	}
	return len(bs) - 1
}

func simulate(policy string, churn float64, minutes int) {
	const oldBackends, newBackends, perBackend = 10, 2, 100
	bs := make([]*backend, oldBackends+newBackends)
	for i := range bs {
		bs[i] = &backend{}
	}
	for i := 0; i < oldBackends; i++ {
		bs[i].conns = perBackend
	}
	total := oldBackends * perBackend
	rnd := rand.New(rand.NewSource(7))
	target := 2 * float64(total) / float64(len(bs))

	fmt.Printf("%-10s churn=%2.0f%%/min ", policy, churn*100)
	half := 0
	for m := 1; m <= minutes; m++ {
		moves := 0
		for i := 0; i < total; i++ {
			if rnd.Float64() < churn {
				moves++
			}
		}
		for i := 0; i < moves; i++ {
			from := pickSource(bs, total, rnd)
			bs[from].conns--
			to := 0
			if policy == "round_robin" {
				to = rnd.Intn(len(bs))
			} else {
				for j := 1; j < len(bs); j++ {
					if bs[j].conns < bs[to].conns {
						to = j
					}
				}
			}
			bs[to].conns++
		}
		got := float64(bs[oldBackends].conns + bs[oldBackends+1].conns)
		if half == 0 && got >= target/2 {
			half = m
		}
		if m == 5 || m == 10 || m == 30 || m == 60 {
			fmt.Printf(" t=%2d:%4.1f%%", m, 100*got/float64(total))
		}
	}
	fmt.Printf(" | should=%.1f%%, half_at=%dmin\n", 100*target/float64(total), half)
}

func main() {
	fmt.Println("new backend share: 10 old x 100 conns + 2 new backends")
	for _, churn := range []float64{0.02, 0.05, 0.20} {
		simulate("round_robin", churn, 60)
		simulate("least_conn", churn, 60)
	}
}
