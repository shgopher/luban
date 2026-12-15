package main

import "fmt"

type boot struct {
	name   string
	grub   bool // 屏幕停在 grub> / grub rescue>
	linux  bool // dmesg 里出现过 Linux version
	dracut bool // 出现 dracut:/# 或 initqueue timeout
	target bool // 出现 Reached target 或 login
}

func bit(v bool) int {
	if v {
		return 1
	}
	return 0
}

// stage 只按三个边界判据把故障归到一段，不猜根因。
func stage(b boot) string {
	switch {
	case !b.linux && b.grub:
		return "引导器"
	case !b.linux:
		return "固件或内核解压"
	case b.dracut:
		return "initramfs 与根切换"
	case b.target:
		return "1 号进程与 target"
	default:
		return "内核初始化"
	}
}

func main() {
	cases := []boot{
		{"A", true, false, false, false},
		{"B", false, false, false, false},
		{"C", false, true, true, false},
		{"D", false, true, false, true},
		{"E", false, true, false, false},
	}
	for _, b := range cases {
		fmt.Printf("%s grub=%d linux=%d dracut=%d target=%d -> %s\n",
			b.name, bit(b.grub), bit(b.linux), bit(b.dracut), bit(b.target), stage(b))
	}
}
