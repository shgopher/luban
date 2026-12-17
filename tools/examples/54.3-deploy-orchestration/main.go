package main

import "fmt"

const (
	imageOld = "order@sha256:old"
	imageNew = "order@sha256:new"
)

type pod struct {
	name  string
	image string
	ready bool
}

// probe 模拟就绪探针：healthy=false 时，新镜像永远不 ready。
// ready 不是“进程起来了”，而是“能接住流量了”——这正是门禁与 liveness 的分界线。
func probe(p pod, healthy bool, round int) bool {
	if p.image == imageOld {
		return true
	}
	return healthy && round >= 2
}

type orchestrator struct {
	replicas int
	image    string
	old      []pod
	fresh    []pod
}

// step 是控制器的一轮：只做“把实际推向期望”的动作，不做别的。
func (o *orchestrator) step(healthy bool, round int) []string {
	var actions []string

	// ① 先起新实例（surge），旧实例仍在服务——没有这一步，失败就是全站中断。
	for len(o.fresh) < o.replicas {
		name := fmt.Sprintf("order-new-%d", len(o.fresh)+1)
		o.fresh = append(o.fresh, pod{name: name, image: o.image})
		actions = append(actions, "create "+name)
	}
	// ② 探针判定每个新实例是否可接流量。
	for i := range o.fresh {
		if !o.fresh[i].ready && probe(o.fresh[i], healthy, round) {
			o.fresh[i].ready = true
			actions = append(actions, "ready "+o.fresh[i].name)
		}
	}
	// ③ 门禁：新实例全部 ready 才允许删旧实例。
	ready := 0
	for _, p := range o.fresh {
		if p.ready {
			ready++
		}
	}
	if ready == o.replicas && len(o.old) > 0 {
		actions = append(actions, fmt.Sprintf("gate passed: delete %d old", len(o.old)))
		o.old = nil
	}
	return actions
}

func (o *orchestrator) readyOld() int {
	n := 0
	for _, p := range o.old {
		if p.ready {
			n++
		}
	}
	return n
}

func (o *orchestrator) readyNew() int {
	n := 0
	for _, p := range o.fresh {
		if p.ready {
			n++
		}
	}
	return n
}

func oldPods(n int) []pod {
	out := make([]pod, n)
	for i := range out {
		out[i] = pod{name: fmt.Sprintf("order-old-%d", i+1), image: imageOld, ready: true}
	}
	return out
}

func main() {
	for _, tc := range []struct {
		name    string
		healthy bool
	}{
		{"场景 A：新版本健康", true},
		{"场景 B：新版本永远不 ready", false},
	} {
		fmt.Println("==", tc.name, "==")
		o := &orchestrator{replicas: 3, image: imageNew, old: oldPods(3)}
		converged := false
		for round := 1; round <= 3; round++ {
			actions := o.step(tc.healthy, round)
			fmt.Printf("round %d  旧 %d/3 ready  新 %d/3 ready  actions=%v\n",
				round, o.readyOld(), o.readyNew(), actions)
			if o.readyNew() == 3 && len(o.old) == 0 {
				fmt.Printf("converged in %d rounds: image=%s ready=3/3\n", round, o.image)
				converged = true
				break
			}
		}
		if !converged {
			// 门禁超时：删掉不健康的新实例，旧实例原样保留。
			fmt.Printf("gate timeout after 3 rounds (≈30s) → delete %d new, keep %d old\n",
				len(o.fresh), len(o.old))
			o.fresh = nil
			fmt.Printf("result: 部署失败，服务仍由旧版本承接 ready=%d/3\n", o.readyOld())
			fmt.Println("下一轮 reconcile 会重新尝试；失败不会把旧版本推平")
		} else {
			// 幂等：同一份期望再跑一轮，没有新动作。
			again := o.step(tc.healthy, 4)
			fmt.Printf("再跑一轮（幂等检查）：actions=%v\n", again)
		}
		fmt.Println()
	}
}
