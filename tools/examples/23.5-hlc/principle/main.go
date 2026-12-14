package main

import "fmt"

// HLC 是一个物理时间分量加一个逻辑计数；两者一起比较才有全序。
type HLC struct {
	pt int64
	l  uint32
}

func max3(a, b, c int64) int64 {
	if b > a {
		a = b
	}
	if c > a {
		a = c
	}
	return a
}

// Tick：本地事件或发送事件。假时钟 now 由测试给定，便于复跑回拨。
func (h *HLC) Tick(now int64) (string, int64, uint32) {
	if now > h.pt {
		h.pt, h.l = now, 0
		return "now 胜出（逻辑清零）", h.pt, h.l
	}
	h.l++
	return "now 未前进（逻辑+1）", h.pt, h.l
}

// Recv：收到消息 (mPt,mL)。物理分量取三者最大，逻辑分量按四种分支递增。
func (h *HLC) Recv(mPt int64, mL uint32, now int64) (string, int64, uint32) {
	mx := max3(now, h.pt, mPt)
	branch := ""
	switch {
	case mx == h.pt && mx == mPt:
		if h.l > mL {
			h.l++
		} else {
			h.l = mL + 1
		}
		branch = "本地与消息同 pt（较大 l +1）"
	case mx == h.pt:
		h.l++
		branch = "本地 pt 胜出（逻辑+1）"
	case mx == mPt:
		h.l = mL + 1
		branch = "消息 pt 胜出（消息 l +1）"
	default:
		h.l = 0
		branch = "now 胜出（逻辑清零）"
	}
	h.pt = mx
	return branch, h.pt, h.l
}

func show(step int, node, action, branch string, pt int64, l uint32) {
	fmt.Printf("%d  %s  %-16s  %-28s  (%d,%d)\n", step, node, action, branch, pt, l)
}

func main() {
	fmt.Println("步  节点  动作               分支                          (pt,l)")
	a, b := &HLC{}, &HLC{}
	c := &HLC{pt: 100, l: 5} // 第三个节点先攒到 (100,5)，用来触发「同 pt」分支
	br, pt, l := a.Tick(100)
	show(1, "A", "本地事件 now=100", br, pt, l)
	br, pt, l = a.Tick(100)
	show(2, "A", "发送事件 now=100", br, pt, l)
	br, pt, l = b.Recv(pt, l, 99)
	show(3, "B", "收 A now=99", br, pt, l)
	mPt, mL := pt, l
	br, pt, l = b.Tick(103)
	show(4, "B", "本地事件 now=103", br, pt, l)
	br, pt, l = b.Tick(101)
	show(5, "B", "回拨到 now=101", br, pt, l)
	br, pt, l = a.Recv(pt, l, 100)
	show(6, "A", "收 B now=100", br, pt, l)
	br, pt, l = c.Recv(mPt, mL, 100)
	show(7, "C", "收 A now=100", br, pt, l)
	br, pt, l = a.Tick(104)
	show(8, "A", "本地事件 now=104", br, pt, l)
}
