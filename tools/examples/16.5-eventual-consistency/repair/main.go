package main

import (
	"fmt"
	"hash/fnv"
	"sort"
)

// 版本化 key：版本号越大越新；读修复、hinted handoff、Merkle 比对都只认版本号。
type item struct {
	val string
	ver int
}

func write(dst map[string]item, key string, it item) bool {
	old, ok := dst[key]
	if ok && old.ver >= it.ver {
		return false // 旧版本或重复版本不覆盖，保证重放幂等
	}
	dst[key] = it
	return true
}

type node struct {
	hash        uint64
	lo, hi      int
	left, right *node
}

func leafHash(k string, rep map[string]item) uint64 {
	h := fnv.New64a()
	it, ok := rep[k]
	if !ok {
		fmt.Fprintf(h, "%s=missing", k)
	} else {
		fmt.Fprintf(h, "%s=%d:%s", k, it.ver, it.val)
	}
	return h.Sum64()
}

func buildTree(keys []string, rep map[string]item, lo, hi int) *node {
	if hi-lo == 1 {
		return &node{hash: leafHash(keys[lo], rep), lo: lo, hi: hi}
	}
	mid := (lo + hi) / 2
	l := buildTree(keys, rep, lo, mid)
	r := buildTree(keys, rep, mid, hi)
	h := fnv.New64a()
	fmt.Fprintf(h, "%d|%d", l.hash, r.hash)
	return &node{hash: h.Sum64(), lo: lo, hi: hi, left: l, right: r}
}

func compare(a, b *node, keys []string, diff *[]string, compared *int) {
	*compared++
	if a.hash == b.hash {
		return // 子树相同，整块跳过
	}
	if a.hi-a.lo == 1 {
		*diff = append(*diff, keys[a.lo])
		return
	}
	compare(a.left, b.left, keys, diff, compared)
	compare(a.right, b.right, keys, diff, compared)
}

func main() {
	// 场景 1：R=2 读到 A(v3) 和 B(v1)，取最高版本回写 B 与 C。
	fmt.Println("== 场景 1：读修复（R=2，读到旧副本） ==")
	A := map[string]item{"order:7": {"paid", 3}}
	B := map[string]item{"order:7": {"created", 1}}
	C := map[string]item{"order:7": {"created", 2}}
	read := []struct {
		name string
		rep  map[string]item
	}{{"A", A}, {"B", B}}
	best := item{}
	bestName := ""
	for _, r := range read {
		it := r.rep["order:7"]
		fmt.Printf("读 %s: ver=%d val=%s\n", r.name, it.ver, it.val)
		if it.ver > best.ver {
			best, bestName = it, r.name
		}
	}
	repaired := 0
	for _, rep := range []map[string]item{A, B, C} {
		if write(rep, "order:7", best) {
			repaired++
		}
	}
	fmt.Printf("返回最新：%s@v%d（来自 %s）\n", best.val, best.ver, bestName)
	fmt.Printf("回写旧副本：repaired=%d  A=v%d B=v%d C=v%d\n", repaired, A["order:7"].ver, B["order:7"].ver, C["order:7"].ver)

	// 场景 2：B 下线时把写代存为 hint；B 回来后补发并清掉 hint。
	fmt.Println("== 场景 2：hinted handoff（目标宕机，代存再转移） ==")
	hints := map[string]map[string]item{}
	Bstore := map[string]item{"user:9": {"old-name", 2}}
	down := true
	if down {
		hints["B"] = map[string]item{"user:9": {"new-name", 4}}
		fmt.Printf("B down：写 user:9@v4 不能直送，A 代存 hint(B)=%s@v%d\n", hints["B"]["user:9"].val, hints["B"]["user:9"].ver)
		fmt.Printf("第一次重试 B 仍失败：hint 保留（剩余 key=%d）\n", len(hints["B"]))
	}
	down = false
	for k, it := range hints["B"] {
		write(Bstore, k, it)
	}
	delete(hints, "B")
	fmt.Printf("B 恢复：补发 user:9@v4 -> B 现在 %s@v%d，hints=%d\n", Bstore["user:9"].val, Bstore["user:9"].ver, len(hints))
	write(Bstore, "user:9", item{"late", 4})
	fmt.Printf("迟到 hint v4 重放：B 仍为 %s@v%d（版本比较拒绝旧写）\n", Bstore["user:9"].val, Bstore["user:9"].ver)

	// 场景 3：Merkle 树只沿不同分支下钻，定位差异 key。
	fmt.Println("== 场景 3：Merkle 反熵（只传差异块） ==")
	keys := []string{"k0", "k1", "k2", "k3", "k4", "k5", "k6", "k7"}
	RA := map[string]item{}
	RB := map[string]item{}
	for i, k := range keys {
		RA[k] = item{"v", i + 1}
		RB[k] = item{"v", i + 1}
	}
	RB["k2"] = item{"old", 1}
	delete(RB, "k5")
	RB["k7"] = item{"old", 2}

	treeA := buildTree(keys, RA, 0, len(keys))
	treeB := buildTree(keys, RB, 0, len(keys))
	fmt.Printf("根哈希相同？%v（A=%x B=%x）\n", treeA.hash == treeB.hash, treeA.hash&0xffff, treeB.hash&0xffff)
	diff := []string{}
	compared := 0
	compare(treeA, treeB, keys, &diff, &compared)
	sort.Strings(diff)
	fmt.Printf("逐层比较节点数=%d（整棵树 15 个节点，未全量传输 8 个叶子）\n", compared)
	fmt.Printf("定位差异 key=%v\n", diff)
	fixed := 0
	for _, k := range keys {
		a := RA[k]
		b, bok := RB[k]
		if !bok || b.ver < a.ver {
			write(RB, k, a)
			fixed++
		}
	}
	treeB2 := buildTree(keys, RB, 0, len(keys))
	fmt.Printf("只补 %d 个 key 后根哈希相同？%v\n", fixed, treeA.hash == treeB2.hash)
}
