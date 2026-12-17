package main

import "fmt"

type stage struct {
	name string
	min  float64
}
type mode struct {
	name            string
	hit             float64
	shard, parallel bool
}

func cp(st []stage, m mode) float64 {
	var deps, compile, unit, integ, pack float64
	for _, s := range st {
		switch s.name {
		case "checkout":
			deps += s.min
		case "deps":
			deps += s.min * (1 - m.hit)
		case "compile":
			compile += s.min * (1 - m.hit)
		case "unit":
			unit = s.min
			if m.shard {
				unit = s.min/4 + 0.3
			}
		case "integration":
			integ = s.min
		case "package":
			pack = s.min
		}
	}
	tail := unit + integ
	if m.parallel {
		tail = unit
		if integ > tail {
			tail = integ
		}
	}
	return deps + compile + tail + pack
}

func main() {
	st := []stage{{"checkout", .5}, {"deps", 3}, {"compile", 4}, {"unit", 6}, {"integration", 5}, {"package", 1}}
	ms := []mode{{"冷构建(串行,无缓存)", 0, false, false}, {"缓存+分片+并行", 1, true, true}, {"命中率 90%", .9, true, true}, {"命中率 99%", .99, true, true}}
	for _, m := range ms {
		fmt.Printf("%-24s %6.1f min\n", m.name, cp(st, m))
	}
	fmt.Println("边际节省：")
	prev := cp(st, mode{hit: 0, shard: true, parallel: true})
	for _, h := range []float64{.5, .8, .9, .99} {
		cur := cp(st, mode{hit: h, shard: true, parallel: true})
		fmt.Printf("  %4.0f%% → 相比上一档省 %4.1f min\n", h*100, prev-cur)
		prev = cur
	}
}
