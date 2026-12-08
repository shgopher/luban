package main

import "fmt"

type State uint8

const (
	Created State = iota
	Paid
	Shipped
	Closed
)

var stateName = [...]string{"created", "paid", "shipped", "closed"}

func (s State) String() string { return stateName[s] }

type Event uint8

const (
	EvPay Event = iota
	EvShip
	EvClose
)

var eventName = [...]string{"pay", "ship", "close"}

type edge struct {
	next State
	ok   bool
}

// trans[当前状态][事件]：表里没有的边就是非法转移
var trans = [4][3]edge{
	Created: {EvPay: {Paid, true}, EvClose: {Closed, true}},
	Paid:    {EvShip: {Shipped, true}, EvClose: {Closed, true}},
	Shipped: {EvClose: {Closed, true}},
}

func fire(s State, e Event) (State, error) {
	if ed := trans[s][e]; ed.ok {
		return ed.next, nil
	}
	return s, fmt.Errorf("illegal: %s -/-> %s", s, eventName[e])
}
