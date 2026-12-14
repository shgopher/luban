// 21.15 原理版：哈希链 + Merkle 证明，纯 Go，不依赖任何外部组件。
// 两条结论都能手算核对：改前面一条记录，后面的 id 全变；证明一笔交易只需 log2(n) 个兄弟哈希。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// h 按给定顺序拼接若干字节再取 SHA-256：左在前、右在后，交换就得到不同摘要。
func h(parts ...[]byte) []byte {
	x := sha256.New()
	for _, p := range parts {
		x.Write(p)
	}
	return x.Sum(nil)
}

func short(b []byte) string { return hex.EncodeToString(b)[:12] }

// chain 把每条记录与「上一条的 id」拼起来哈希，得到一条前后咬合的链。
func chain(records []string) [][]byte {
	out := make([][]byte, 0, len(records))
	var prev []byte
	for _, r := range records {
		prev = h([]byte(r), prev)
		out = append(out, prev)
	}
	return out
}

// firstDiff 返回两条链第一个不同的下标，-1 表示完全相同。
func firstDiff(a, b [][]byte) int {
	for i := range a {
		if hex.EncodeToString(a[i]) != hex.EncodeToString(b[i]) {
			return i
		}
	}
	return -1
}

// levels 自底向上建树：levels[0] 是叶子，最后一层只有根。
// 奇数个节点时最后一个和自己配对（比特币的做法），保证每层都能两两合并。
func levels(txs []string) [][][]byte {
	level := make([][]byte, len(txs))
	for i, tx := range txs {
		level[i] = h([]byte(tx))
	}
	all := [][][]byte{level}
	for len(level) > 1 {
		next := make([][]byte, 0, (len(level)+1)/2)
		for i := 0; i < len(level); i += 2 {
			r := i + 1
			if r == len(level) {
				r = i
			}
			next = append(next, h(level[i], level[r]))
		}
		all = append(all, next)
		level = next
	}
	return all
}

// siblings 取出某层某个下标对应的兄弟哈希；兄弟在左还是在右由下标奇偶决定。
func siblings(tree [][][]byte, idx int) [][]byte {
	path := make([][]byte, 0, len(tree)-1)
	for l := 0; l < len(tree)-1; l++ {
		s := idx ^ 1
		if s >= len(tree[l]) {
			s = idx
		}
		path = append(path, tree[l][s])
		idx /= 2
	}
	return path
}

// recompute 用「自己 + 兄弟」重算根，并把每一步结果返回给手算表核对。
func recompute(leaf []byte, path [][]byte, idx int) ([][]byte, []byte) {
	cur := leaf
	steps := make([][]byte, 0, len(path))
	for _, sib := range path {
		if idx%2 == 0 {
			cur = h(cur, sib) // 自己是左孩子
		} else {
			cur = h(sib, cur) // 自己是右孩子，兄弟在前
		}
		steps = append(steps, cur)
		idx /= 2
	}
	return steps, cur
}

func changedPerLevel(a, b [][][]byte) []int {
	out := make([]int, len(a))
	for l := range a {
		for i := range a[l] {
			if hex.EncodeToString(a[l][i]) != hex.EncodeToString(b[l][i]) {
				out[l]++
			}
		}
	}
	return out
}

func main() {
	recs := []string{"a:recharge 2", "b:pay 3", "c:refund 1", "d:pay 5"}
	before := chain(recs)
	fmt.Println("哈希链：4 条记录的 id（各取前 12 位）")
	for i, id := range before {
		fmt.Printf("  id[%d] = %s\n", i, short(id))
	}
	recs[2] = "c:refund 9"
	after := chain(recs)
	d := firstDiff(before, after)
	fmt.Printf("把第 3 条改成 c:refund 9 → 第一个不同的 id 下标 = %d，需重算 %d 个哈希（共 %d 条）\n", d, len(before)-d, len(before))

	txs := []string{
		"alice->bob 2", "carol->dave 3", "bob->carol 1", "dave->erin 5",
		"erin->frank 1", "frank->alice 4", "alice->carol 2", "bob->dave 7",
	}
	tree := levels(txs)
	fmt.Printf("\nMerkle：%d 笔交易，%d 层（8→4→2→1）\n", len(txs), len(tree))
	fmt.Printf("merkle root = %x\n", tree[len(tree)-1][0])

	idx := 3 // 第 4 笔交易，下标从 0 开始
	path := siblings(tree, idx)
	fmt.Printf("第 4 笔交易的兄弟路径（自底向上，各取前 12 位）=")
	for _, s := range path {
		fmt.Printf(" %s", short(s))
	}
	fmt.Printf("\n证明路径长度 = %d 个哈希\n", len(path))

	steps, got := recompute(h([]byte(txs[idx])), path, idx)
	fmt.Printf("手算重算路径：叶子=%s", short(h([]byte(txs[idx]))))
	for i, s := range steps {
		fmt.Printf(" → 第%d步=%s", i+1, short(s))
	}
	fmt.Printf("\n用叶子 + %d 个兄弟哈希重算的根 = %x，与树根一致 = %v\n", len(path), got, hex.EncodeToString(got) == hex.EncodeToString(tree[len(tree)-1][0]))

	txs[idx] = "dave->erin 6"
	afterTree := levels(txs)
	fmt.Printf("把第 4 笔改成 dave->erin 6 → 篡改后 root = %x\n", afterTree[len(afterTree)-1][0])
	fmt.Printf("检测到篡改 = %v\n", hex.EncodeToString(tree[len(tree)-1][0]) != hex.EncodeToString(afterTree[len(afterTree)-1][0]))
	fmt.Printf("每层变化的节点数 = %v（叶子总数 %d）\n", changedPerLevel(tree, afterTree), len(txs))
}
