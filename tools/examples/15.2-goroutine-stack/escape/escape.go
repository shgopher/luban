package main

type point struct{ x int }

func onStack() int {
	p := point{x: 7}
	return p.x
}

func toHeap() *point {
	p := point{x: 7}
	return &p
}

func main() {
	println(onStack(), toHeap().x)
}
