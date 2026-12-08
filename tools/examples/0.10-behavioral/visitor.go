package main

import (
	"fmt"
	"strings"
)

// 4 种节点：类型集是封闭的，新增操作是常事。
type Expr interface{ expr() }

type Num struct{ V int }
type Add struct{ L, R Expr }
type Sub struct{ L, R Expr }
type Mul struct{ L, R Expr }
type Div struct{ L, R Expr }

func (*Num) expr() {}
func (*Add) expr() {}
func (*Sub) expr() {}
func (*Mul) expr() {}
func (*Div) expr() {}

type Visitor interface {
	VisitNum(*Num)
	VisitAdd(*Add)
	VisitSub(*Sub)
	VisitMul(*Mul)
}

// Walk 是双分派的第一跳：先按节点类型选 VisitX，再由访问者决定做什么。
func Walk(e Expr, v Visitor) {
	switch n := e.(type) {
	case *Num:
		v.VisitNum(n)
	case *Add:
		v.VisitAdd(n)
	case *Sub:
		v.VisitSub(n)
	case *Mul:
		v.VisitMul(n)
	}
}

type printer struct{ b strings.Builder }

func (p *printer) VisitNum(n *Num) { fmt.Fprintf(&p.b, "%d", n.V) }
func (p *printer) VisitAdd(n *Add) {
	p.b.WriteString("(+ ")
	Walk(n.L, p)
	p.b.WriteString(" ")
	Walk(n.R, p)
	p.b.WriteString(")")
}
func (p *printer) VisitSub(n *Sub) {
	p.b.WriteString("(- ")
	Walk(n.L, p)
	p.b.WriteString(" ")
	Walk(n.R, p)
	p.b.WriteString(")")
}
func (p *printer) VisitMul(n *Mul) {
	p.b.WriteString("(* ")
	Walk(n.L, p)
	p.b.WriteString(" ")
	Walk(n.R, p)
	p.b.WriteString(")")
}

type evaluator struct{ v int }

func (e *evaluator) VisitNum(n *Num) { e.v = n.V }
func (e *evaluator) VisitAdd(n *Add) { Walk(n.L, e); l := e.v; Walk(n.R, e); e.v = l + e.v }
func (e *evaluator) VisitSub(n *Sub) { Walk(n.L, e); l := e.v; Walk(n.R, e); e.v = l - e.v }
func (e *evaluator) VisitMul(n *Mul) { Walk(n.L, e); l := e.v; Walk(n.R, e); e.v = l * e.v }

// 同样的两个操作，用 type switch 写一遍。
func printTS(e Expr) string {
	switch n := e.(type) {
	case *Num:
		return fmt.Sprint(n.V)
	case *Add:
		return "(+ " + printTS(n.L) + " " + printTS(n.R) + ")"
	case *Sub:
		return "(- " + printTS(n.L) + " " + printTS(n.R) + ")"
	case *Mul:
		return "(* " + printTS(n.L) + " " + printTS(n.R) + ")"
	}
	return ""
}

func evalTS(e Expr) int {
	switch n := e.(type) {
	case *Num:
		return n.V
	case *Add:
		return evalTS(n.L) + evalTS(n.R)
	case *Sub:
		return evalTS(n.L) - evalTS(n.R)
	case *Mul:
		return evalTS(n.L) * evalTS(n.R)
	}
	return 0
}

// 新增一个 Div 节点，但旧的 type switch 没跟上：编译通过，结果静默错。
func printTSStale(e Expr) string {
	switch n := e.(type) {
	case *Num:
		return fmt.Sprint(n.V)
	case *Add:
		return "(+ " + printTSStale(n.L) + " " + printTSStale(n.R) + ")"
	case *Sub:
		return "(- " + printTSStale(n.L) + " " + printTSStale(n.R) + ")"
	case *Mul:
		return "(* " + printTSStale(n.L) + " " + printTSStale(n.R) + ")"
	}
	return "" // Div 落到这里
}

func evalTSStale(e Expr) int {
	switch n := e.(type) {
	case *Num:
		return n.V
	case *Add:
		return evalTSStale(n.L) + evalTSStale(n.R)
	case *Sub:
		return evalTSStale(n.L) - evalTSStale(n.R)
	case *Mul:
		return evalTSStale(n.L) * evalTSStale(n.R)
	}
	return 0 // Div 落到这里
}
