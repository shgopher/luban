package main

import (
	"crypto/sha256"
	"fmt"
	"math/rand"
)

// Version 是一次训练产出的不可变制品：注册之后只读，Hash 是它的身份证。
type Version struct {
	Name      string
	Hash      string
	ErrorRate float64
}

// Registry 保存所有 Version，以及两个名字可能变的别名指针。
type Registry struct {
	Versions map[string]Version
	Stable   string
	Canary   string
}

func register(name, content string, errRate float64) Version {
	sum := sha256.Sum256([]byte(content))
	return Version{
		Name:      name,
		Hash:      "sha256:" + fmt.Sprintf("%x", sum)[:12],
		ErrorRate: errRate, // 原理演示里直接给定：真实环境由线上监控统计
	}
}

// pick 按 canaryPct 的比例把请求分给 canary，其余给 stable。
func (r *Registry) pick(canaryPct int, rr *rand.Rand) Version {
	if r.Canary != "" && rr.Intn(100) < canaryPct {
		return r.Versions[r.Canary]
	}
	return r.Versions[r.Stable]
}

func serve(r *Registry, n, canaryPct int, rr *rand.Rand) int {
	errs := 0
	for i := 0; i < n; i++ {
		v := r.pick(canaryPct, rr)
		if rr.Float64() < v.ErrorRate { // 模拟这个请求是否出错
			errs++
		}
	}
	return errs
}

func main() {
	reg := &Registry{
		Versions: map[string]Version{
			"v1": register("v1", "churn-v1-model+feature-spec", 0.030),
			"v2": register("v2", "churn-v2-model+feature-spec", 0.010),
			"v3": register("v3", "churn-v3-model+feature-spec", 0.200),
		},
		Stable: "v2",
	}

	fmt.Println("=== 注册表里的不可变版本 ===")
	for _, name := range []string{"v1", "v2", "v3"} {
		v := reg.Versions[name]
		fmt.Printf("  %s hash=%s 错误率=%.1f%%\n", v.Name, v.Hash, v.ErrorRate*100)
	}

	r := rand.New(rand.NewSource(42))
	reg.Canary = "v3"
	e1 := serve(reg, 2000, 10, r)
	fmt.Printf("\n金丝雀 10%%：2000 次请求，错误 %d（%.2f%%）\n", e1, float64(e1)/2000*100)

	// 错误决定：把 v3 提为 stable、清空 canary，2000 个请求全打到坏模型。
	reg.Stable = "v3"
	reg.Canary = ""
	e2 := serve(reg, 2000, 0, r)
	fmt.Printf("全量 v3：2000 次请求，错误 %d（%.2f%%）\n", e2, float64(e2)/2000*100)

	// 回滚：只把 stable 这个字符串改回 "v2"，不重新训练、不重新打包。
	reg.Stable = "v2"
	e3 := serve(reg, 500, 0, r)
	fmt.Printf("回滚到 v2：500 次请求，错误 %d（%.2f%%）\n", e3, float64(e3)/500*100)

	fmt.Println("\n=== 回滚要记住的四条 ===")
	fmt.Println("1) 版本不可变：同一个 hash 永远指向同一份制品，回滚不重新打包")
	fmt.Println("2) 回滚只切别名：stable 从 v3 指回 v2，请求处理逻辑不用改")
	fmt.Println("3) 监控触发：错误率超过基线阈值就停止放量并切回")
	fmt.Println("4) 一起回滚：模型 hash + 特征 spec + 训练数据快照是同一个版本单元")
}
