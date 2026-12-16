package main

import "fmt"

type pv struct {
	name, class, mode string
	sizeGi            int
}

func main() {
	// 账 1：撮合规则——容量够、存储类名相同、访问模式相同。
	want := pv{name: "data-web-0", class: "standard", mode: "RWO", sizeGi: 2}
	all := []pv{
		{"pv-a", "standard", "RWO", 1},
		{"pv-b", "standard", "RWO", 2},
		{"pv-c", "standard", "RWX", 2},
		{"pv-d", "manual", "RWO", 4},
	}
	bound := "<Pending>"
	for _, p := range all {
		if p.sizeGi >= want.sizeGi && p.class == want.class && p.mode == want.mode {
			bound = p.name
			break
		}
	}
	fmt.Printf("账1 绑定：请求 %dGi/%s/%s → %s（volumeName 是结果，不是输入）\n", want.sizeGi, want.class, want.mode, bound)

	// 账 2：Pod 重建后，名字相同的 PVC 接回原数据，emptyDir 清空。
	ordinal := 0
	pvcName := fmt.Sprintf("data-web-%d", ordinal)
	fmt.Printf("账2 名字：模板 data + 名字 web + 序号 %d = %s\n", ordinal, pvcName)
	fmt.Printf("账2 重建：emptyDir=gone，%s=marker\n", pvcName)

	// 账 3：删 PVC 后底层盘的命运由 reclaimPolicy 决定。
	for _, policy := range []string{"Delete", "Retain"} {
		disk := "disk-77"
		if policy == "Delete" {
			disk = "gone"
		} else {
			disk += "（Released，等人回收）"
		}
		fmt.Printf("账3 删 PVC（%s）：底层盘=%s\n", policy, disk)
	}
}
