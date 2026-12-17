package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// semver.org 2.0.0 §11 的优先级：三段数字 → 预发布标识符 → build metadata 不参与。
type V struct {
	core [3]int
	pre  []string
}

// parse 丢掉 + 之后的 build metadata：它只标出处，不决定谁新。
func parse(s string) V {
	var v V
	s = strings.SplitN(s, "+", 2)[0]
	core, pre, has := strings.Cut(s, "-")
	for i, p := range strings.Split(core, ".") {
		v.core[i], _ = strconv.Atoi(p) // 本例输入保证是三段数字
	}
	if has {
		v.pre = strings.Split(pre, ".")
	}
	return v
}

func num(s string) (int, bool) { n, err := strconv.Atoi(s); return n, err == nil }

func less(a, b V) bool {
	for i := 0; i < 3; i++ {
		if a.core[i] != b.core[i] {
			return a.core[i] < b.core[i]
		}
	}
	if len(a.pre) == 0 || len(b.pre) == 0 {
		return len(a.pre) > 0 && len(b.pre) == 0 // 正式版大于任何预发布版
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		an, aok := num(a.pre[i])
		bn, bok := num(b.pre[i])
		switch {
		case aok && bok && an != bn:
			return an < bn // 数字按数值比，2 < 11
		case aok != bok:
			return aok // 数字标识符小于字母标识符
		case !aok && a.pre[i] != b.pre[i]:
			return a.pre[i] < b.pre[i] // 字母按字典序
		}
	}
	return len(a.pre) < len(b.pre) // 前缀相同，标识符少的更小
}

func main() {
	spec := []string{ // §11 给出的链，故意打乱
		"1.0.0", "1.0.0-rc.1", "1.0.0-beta.11", "1.0.0-beta.2",
		"1.0.0-beta", "1.0.0-alpha.beta", "1.0.0-alpha.1", "1.0.0-alpha",
	}
	vs := make([]V, len(spec))
	for i, s := range spec {
		vs[i] = parse(s)
	}
	sort.Slice(vs, func(i, j int) bool { return less(vs[i], vs[j]) })
	for i, v := range vs {
		s := fmt.Sprintf("%d.%d.%d", v.core[0], v.core[1], v.core[2])
		if len(v.pre) > 0 {
			s += "-" + strings.Join(v.pre, ".")
		}
		fmt.Printf("%d. %s\n", i+1, s)
	}
	a, b := parse("1.0.0+build.1"), parse("1.0.0+build.999")
	fmt.Printf("\nbuild 不参与比较：1.0.0+build.1 == 1.0.0+build.999 -> %v\n", !less(a, b) && !less(b, a))
}
