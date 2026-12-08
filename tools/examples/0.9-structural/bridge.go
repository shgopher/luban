package main

import "fmt"

// 两条轴：形状（抽象）与渲染（实现）。每个渲染器只提供「画基本图元」的能力。
type Renderer interface {
	DrawCircle(r int) string
	DrawRect(w, h int) string
}

type Shape interface {
	Draw() string
}

type asciiRenderer struct{}

func (asciiRenderer) DrawCircle(r int) string  { return fmt.Sprintf("(ascii circle r=%d)", r) }
func (asciiRenderer) DrawRect(w, h int) string { return fmt.Sprintf("(ascii rect %dx%d)", w, h) }

type svgRenderer struct{}

func (svgRenderer) DrawCircle(r int) string  { return fmt.Sprintf("<circle r=%d/>", r) }
func (svgRenderer) DrawRect(w, h int) string { return fmt.Sprintf("<rect width=%d height=%d/>", w, h) }

// Circle / Rect 持有 Renderer，组合而不是继承 —— 这就是桥接在 Go 里的全部。
type Circle struct {
	r int
	d Renderer
}

func (c Circle) Draw() string { return c.d.DrawCircle(c.r) }

type Rect struct {
	w, h int
	d    Renderer
}

func (r Rect) Draw() string { return r.d.DrawRect(r.w, r.h) }
