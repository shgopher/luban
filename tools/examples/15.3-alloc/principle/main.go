package main

import (
	"fmt"
	"strconv"
	"testing"
)

var sink any

type Point struct{ X, Y int64 }

//go:noinline
func value() Point { return Point{1, 2} }

//go:noinline
func pointer() *Point { return &Point{1, 2} }

func show(name string, fn func()) {
	fmt.Printf("%-12s %4.0f allocs/op\n", name, testing.AllocsPerRun(1000, fn))
}

func main() {
	var p Point
	var pp *Point
	show("Value", func() { p = value() })
	show("Pointer", func() { pp = pointer() })
	show("Prealloc", func() { s := make([]int, 0, 1024); for j := 0; j < 1024; j++ { s = append(s, j) }; sink = s })
	show("Grow", func() { var s []int; for j := 0; j < 1024; j++ { s = append(s, j) }; sink = s })
	show("Sprintf", func() { sink = fmt.Sprintf("%d:%d", 7, 14) })
	buf := make([]byte, 0, 32)
	show("AppendInt", func() { buf = buf[:0]; buf = strconv.AppendInt(buf, 7, 10); buf = append(buf, ':'); buf = strconv.AppendInt(buf, 14, 10); sink = string(buf) })
	_, _ = p, pp
}
